package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// pdfcpu otherwise writes a config dir under $HOME and exits the process if it cannot.
func init() { model.ConfigPath = "disable" }

// How a document becomes quiz-sized sections:
//  1. find section starts: the PDF outline (bookmarks), else headings detected from
//     font size / bold, else numbered or well-known headings in the plain text, else
//     none (the whole document is one span)
//  2. drop non-content (references, index, contents...), merge tiny spans into the
//     next one, split huge ones by sub-headings or at paragraph breaks
// Book chapters from an outline are kept as they are unless under ~2/3 of a page.

const (
	tinyChapter = 1500   // below this a book chapter merges into the next
	tinySection = 4000   // ~2 pages: below this a paper/report section merges
	hugeSection = 60000  // ~25 pages: above this a section is split
	hugeChapter = 100000 // ~40 pages: the same for a book chapter from the outline
	partTarget  = 40000  // size of the parts a huge section is cut into
)

type section struct {
	Title    string
	From, To int // pages, 1-based
	Text     string
	Auto     bool // no real title: the LLM names it
}

// ---- document text ----

type doc struct {
	lines     []string
	page      []int // page of each line
	pageStart []int // pageStart[p] = first line of page p (1-based); pageStart[pages+1] = len(lines)
	pages     int
}

func loadDoc(ctx context.Context, path string) (*doc, error) {
	out, err := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-q", path, "-").Output()
	if err != nil {
		return nil, err
	}
	pages := strings.Split(string(out), "\f") // pdftotext ends every page with a form feed
	if len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}
	raw := make([][]string, len(pages))
	for i, p := range pages {
		raw[i] = strings.Split(p, "\n")
	}
	return newDoc(stripRunning(raw)), nil
}

func newDoc(raw [][]string) *doc {
	d := &doc{pages: len(raw), pageStart: make([]int, len(raw)+2)}
	for i, ls := range raw {
		d.pageStart[i+1] = len(d.lines)
		for _, l := range ls {
			d.lines = append(d.lines, strings.TrimRight(l, " \t"))
			d.page = append(d.page, i+1)
		}
	}
	d.pageStart[len(raw)+1] = len(d.lines)
	return d
}

func (d *doc) text(a, b int) string { return strings.TrimSpace(strings.Join(d.lines[a:b], "\n")) }

func (d *doc) start(page int) int { return d.pageStart[min(max(page, 1), d.pages+1)] }

var (
	pageNumLine = regexp.MustCompile(`(?i)^\s*(page\s*)?(\d{1,4}|[ivxlc]{1,7})(\s*(of|/)\s*\d{1,4})?\s*$`)
	digitsRe    = regexp.MustCompile(`\d+`)
)

// stripRunning removes page numbers and lines repeated at the top or bottom of many
// pages (running headers/footers such as the book title or a confidentiality notice).
func stripRunning(pages [][]string) [][]string {
	norm := func(s string) string {
		return strings.Join(strings.Fields(strings.ToLower(digitsRe.ReplaceAllString(s, "#"))), " ")
	}
	edges := func(ls []string) []int { // the first and last 2 non-empty lines
		var idx []int
		for i := 0; i < len(ls) && len(idx) < 2; i++ {
			if strings.TrimSpace(ls[i]) != "" {
				idx = append(idx, i)
			}
		}
		for i, n := len(ls)-1, 0; i >= 2 && n < 2; i-- {
			if strings.TrimSpace(ls[i]) != "" {
				idx = append(idx, i)
				n++
			}
		}
		return idx
	}
	count := map[string]int{}
	for _, ls := range pages {
		seen := map[string]bool{}
		for _, i := range edges(ls) {
			if k := norm(ls[i]); !seen[k] {
				seen[k] = true
				count[k]++
			}
		}
	}
	need := max(3, int(0.3*float64(len(pages))))
	out := make([][]string, len(pages))
	for p, ls := range pages {
		drop := map[int]bool{}
		for _, i := range edges(ls) {
			if pageNumLine.MatchString(ls[i]) || (len(pages) >= 4 && count[norm(ls[i])] >= need) {
				drop[i] = true
			}
		}
		for i, l := range ls {
			if !drop[i] {
				out[p] = append(out[p], l)
			}
		}
	}
	return out
}

// ---- finding section starts ----

type cut struct {
	line  int
	title string
	subs  []cut // lower-level starts inside this section, used to split it if huge
}

var nonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func normTitle(s string) string { return nonAlnum.ReplaceAllString(strings.ToLower(s), "") }

// locate finds the line where a heading starts on its page, preferring lines at or
// after `from` (headings come in reading order, mostly). ok is false if not found.
func (d *doc) locate(page int, title string, from int) (line int, ok bool) {
	t := normTitle(title)
	if t == "" {
		return 0, false
	}
	match := func(i int) bool {
		l := normTitle(d.lines[i])
		// a heading may wrap over two lines, or have its number on the line before
		return l != "" && (l == t || (len(t) >= 6 && strings.HasPrefix(l, t)) || (len(l) >= 6 && strings.HasPrefix(t, l)) || (len(t) >= 6 && strings.HasSuffix(l, t)))
	}
	ps, pe := d.start(page), d.start(page+1)
	for i := max(ps, from); i < pe; i++ {
		if match(i) {
			return i, true
		}
	}
	for i := ps; i < min(from, pe); i++ { // two-column pages: it may come earlier
		if match(i) {
			return i, true
		}
	}
	return ps, false
}

// outlineCuts reads the PDF bookmarks: top level, or one level down when the top
// level holds fewer than 3 entries (a book in "Parts"). Children become subs.
func outlineCuts(d *doc, path string) (cuts []cut) {
	defer func() {
		if recover() != nil { // pdfcpu can panic on odd files; treat as "no outline"
			cuts = nil
		}
	}()
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	bms, err := api.Bookmarks(f, nil)
	if err != nil {
		return nil
	}
	if len(bms) < 3 {
		var flat []pdfcpu.Bookmark
		for _, b := range bms {
			if len(b.Kids) > 0 {
				flat = append(flat, b.Kids...)
			} else {
				flat = append(flat, b)
			}
		}
		bms = flat
	}
	return bookmarkCuts(d, bms)
}

func bookmarkCuts(d *doc, bms []pdfcpu.Bookmark) []cut {
	sort.SliceStable(bms, func(i, j int) bool { return bms[i].PageFrom < bms[j].PageFrom })
	var out []cut
	last := 0
	for _, b := range bms {
		if b.PageFrom < 1 || b.PageFrom > d.pages {
			continue
		}
		at, _ := d.locate(b.PageFrom, b.Title, last) // not found: the bookmark's page top
		c := cut{line: at, title: tidyTitle(b.Title)}
		if len(out) > 0 && c.line <= out[len(out)-1].line {
			continue // same spot as the previous entry
		}
		c.subs = bookmarkCuts(d, b.Kids)
		out = append(out, c)
		last = c.line + 1
	}
	return out
}

// layoutLine is one visual line of text with its font, from `pdftohtml -xml`.
type layoutLine struct {
	page int
	size float64
	bold bool
	text string
}

var (
	tagRe      = regexp.MustCompile(`<[^>]+>`)
	boldFamily = regexp.MustCompile(`(?i)bold|medi|black|heavy|demi`)
)

func layoutLines(ctx context.Context, path string) []layoutLine {
	out, err := exec.CommandContext(ctx, "pdftohtml", "-xml", "-i", "-q", "-stdout", path).Output()
	if err != nil {
		return nil
	}
	type font struct {
		size float64
		bold bool
	}
	fonts := map[string]font{}
	dec := xml.NewDecoder(strings.NewReader(string(out)))
	dec.Strict = false
	var lines []layoutLine
	page, lastTop, lastFont := 0, -100, ""
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(n string) string {
			for _, a := range se.Attr {
				if a.Name.Local == n {
					return a.Value
				}
			}
			return ""
		}
		switch se.Name.Local {
		case "page":
			page, _ = strconv.Atoi(attr("number"))
			lastTop = -100
		case "fontspec":
			sz, _ := strconv.ParseFloat(attr("size"), 64)
			fonts[attr("id")] = font{sz, boldFamily.MatchString(attr("family"))}
		case "text":
			top, _ := strconv.Atoi(attr("top"))
			fid := attr("font")
			var t struct {
				Inner string `xml:",innerxml"`
			}
			if dec.DecodeElement(&t, &se) != nil {
				continue
			}
			txt := strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(t.Inner, "")))
			if txt == "" {
				continue
			}
			f := fonts[fid]
			bold := f.bold || strings.HasPrefix(strings.TrimSpace(t.Inner), "<b>")
			// pieces of one visual line ("1" and "Introduction") share top and font
			if n := len(lines); n > 0 && lines[n-1].page == page && absInt(top-lastTop) <= 3 && fid == lastFont {
				lines[n-1].text += " " + txt
				continue
			}
			lines = append(lines, layoutLine{page: page, size: f.size, bold: bold, text: txt})
			lastTop, lastFont = top, fid
		}
	}
	return lines
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

var (
	numbered   = regexp.MustCompile(`^(\d{1,2}(\.\d{1,2})*\.?|[IVX]{1,4}\.|[A-Z]\.)\s+\p{L}`)
	topNumber  = regexp.MustCompile(`^\d{1,2}\.?\s+\p{Lu}`)
	knownTitle = regexp.MustCompile(`(?i)^(\d{1,2}\.?\s+)?(abstract|introduction|background|related work|prior work|methods?|methodology|approach|design|implementation|experiments?|results|evaluation|discussion|conclusions?|future work|limitations|executive summary|summary|recommendations|key findings|findings|overview|appendix\b.*|references|bibliography|acknowledge?ments?)\s*$`)
)

// headingCuts detects headings by typography: lines in a font larger than the body
// text, or bold and short, that do not read like a sentence. The largest heading
// style used at least twice is the section level; the next one down gives subs.
func headingCuts(d *doc, ll []layoutLine) []cut {
	if len(ll) == 0 {
		return nil
	}
	weight := map[float64]int{}
	repeats := map[string]int{}
	for _, l := range ll {
		weight[l.size] += len(l.text)
		repeats[normTitle(l.text)]++
	}
	body, best := 0.0, 0
	for s, w := range weight {
		if w > best {
			body, best = s, w
		}
	}
	type key struct {
		size float64
		bold bool
	}
	var cands []layoutLine
	for _, l := range ll {
		t := l.text
		r := []rune(t)
		if len(r) < 3 || len(r) > 90 || !strings.ContainsFunc(t, unicode.IsLetter) || repeats[normTitle(t)] > 2 {
			continue // too short/long, no words, or a running header
		}
		if last := r[len(r)-1]; last == ',' || last == ';' || (last == '.' && !numbered.MatchString(t)) {
			continue // reads like a sentence
		}
		bigger := l.size >= body*1.15
		boldHeading := l.bold && l.size >= body && (numbered.MatchString(t) || knownTitle.MatchString(t) || len(r) <= 60)
		if bigger || boldHeading {
			cands = append(cands, l)
		}
	}
	count := map[key]int{}
	onPages := map[key]map[int]bool{}
	for _, c := range cands {
		k := key{c.size, c.bold}
		count[k]++
		if onPages[k] == nil {
			onPages[k] = map[int]bool{}
		}
		onPages[k][c.page] = true
	}
	var levels []key
	for k, n := range count {
		// used at least twice, on 2+ pages (a title block on page 1 is not a level)
		if n >= 2 && n <= 80 && (len(onPages[k]) >= 2 || d.pages <= 2) {
			levels = append(levels, k)
		}
	}
	if len(levels) == 0 {
		return nil
	}
	sort.Slice(levels, func(i, j int) bool {
		if levels[i].size != levels[j].size {
			return levels[i].size > levels[j].size
		}
		return levels[i].bold && !levels[j].bold
	})
	type found struct {
		line, level int
		title       string
	}
	var hs []found
	last := 0
	for _, c := range cands {
		lv := -1
		for i, k := range levels {
			if k == (key{c.size, c.bold}) {
				lv = i
			}
		}
		if lv < 0 || lv > 1 {
			continue
		}
		if at, ok := d.locate(c.page, c.text, last); ok {
			hs = append(hs, found{at, lv, tidyTitle(c.text)})
			last = at + 1
		}
	}
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].line < hs[j].line })
	var out []cut
	for i, h := range hs {
		if i > 0 && h.line == hs[i-1].line {
			continue
		}
		if h.level == 0 {
			out = append(out, cut{line: h.line, title: h.title})
		} else if len(out) > 0 {
			out[len(out)-1].subs = append(out[len(out)-1].subs, cut{line: h.line, title: h.title})
		}
	}
	return out
}

// textCuts is the last structural fallback: top-level numbered or well-known
// headings written in plain text ("3 Results", "Executive Summary") on their own line.
func textCuts(d *doc) []cut {
	var out []cut
	for i, l := range d.lines {
		t := strings.TrimSpace(l)
		if t == "" || len([]rune(t)) > 80 {
			continue
		}
		if (topNumber.MatchString(t) && !strings.HasSuffix(t, ".")) || knownTitle.MatchString(t) {
			out = append(out, cut{line: i, title: tidyTitle(t)})
		}
	}
	return out
}

// ---- document type ----

func classify(d *doc, fromOutline bool, cuts []cut) string {
	head := strings.ToLower(d.text(0, d.start(3)))
	refs, chapters := false, false
	for _, c := range cuts {
		t := strings.ToLower(c.title)
		refs = refs || strings.Contains(t, "references") || strings.Contains(t, "bibliography")
		chapters = chapters || strings.HasPrefix(t, "chapter")
	}
	switch {
	case chapters || (fromOutline && d.pages >= 100):
		return "book"
	case strings.Contains(head, "abstract") && (refs || d.pages <= 60):
		return "paper"
	case d.pages >= 150:
		return "book"
	default:
		return "report"
	}
}

// ---- spans: cutting, cleaning, balancing ----

type span struct {
	start, end int
	title      string
	auto       bool
	subs       []cut
}

var skipTitle = regexp.MustCompile(`(?i)^\s*(\d{1,2}\.?\s+)?(cover|title page|copyright|(table of )?contents|dedication|epigraph|acknowledg|about the (author|publisher)|index|also by|praise for|(end)?notes$|bibliography|references|works cited|further reading|sign up|newsletter)`)

// splitDocument returns the document type and its quiz sections; no sections means
// the PDF has no text layer.
func splitDocument(ctx context.Context, path string, maxChars int) (string, []section, error) {
	d, err := loadDoc(ctx, path)
	if err != nil {
		return "", nil, err
	}
	if len(d.lines) == 0 || len([]rune(d.text(0, len(d.lines)))) < 500 {
		return "", nil, nil
	}
	cuts := outlineCuts(d, path)
	fromOutline := len(cuts) >= 2
	if !fromOutline {
		cuts = headingCuts(d, layoutLines(ctx, path))
		if len(cuts) < 2 {
			cuts = textCuts(d)
		}
	}
	kind := classify(d, fromOutline, cuts)
	return kind, buildSections(d, spansFrom(d, cuts, kind), kind, fromOutline, maxChars), nil
}

var refsLine = regexp.MustCompile(`(?i)^\s*(\d{1,2}\.?\s+)?(references|bibliography|works cited)\s*$`)

// withRefsCut adds a cut at an unlisted "References" heading after the last cut, so
// the reference list is dropped instead of quizzed.
func withRefsCut(d *doc, cuts []cut) []cut {
	from := 0
	if len(cuts) > 0 {
		from = cuts[len(cuts)-1].line + 1
		if skipTitle.MatchString(cuts[len(cuts)-1].title) {
			return cuts
		}
	}
	for i := from; i < len(d.lines); i++ {
		if refsLine.MatchString(d.lines[i]) {
			return append(cuts, cut{line: i, title: "References"})
		}
	}
	return cuts
}

func spansFrom(d *doc, cuts []cut, kind string) []span {
	if kind != "book" {
		cuts = withRefsCut(d, cuts)
	}
	if len(cuts) < 2 { // no usable structure: one span, split later if huge
		end := len(d.lines)
		if len(cuts) == 1 && cuts[0].title == "References" {
			end = cuts[0].line
		}
		return []span{{start: 0, end: end, title: "Full text", auto: true}}
	}
	var out []span
	for i, c := range cuts {
		end := len(d.lines)
		if i+1 < len(cuts) {
			end = cuts[i+1].line
		}
		out = append(out, span{start: c.line, end: end, title: c.title, subs: c.subs})
	}
	// text before the first heading: a book's front matter is dropped; a paper's
	// title and abstract (often not bookmarked) belong with its first section
	if kind != "book" && out[0].start > 0 {
		out[0].start = 0
	}
	return out
}

func buildSections(d *doc, spans []span, kind string, fromOutline bool, maxChars int) []section {
	size := func(s span) int { return len([]rune(d.text(s.start, s.end))) }

	// 1. drop non-content
	var kept []span
	for _, s := range spans {
		if !skipTitle.MatchString(s.title) {
			kept = append(kept, s)
		}
	}
	// 2. merge tiny spans forward (a tiny last one backward)
	tiny, huge := tinySection, hugeSection
	if kind == "book" && fromOutline {
		tiny, huge = tinyChapter, hugeChapter
	}
	var merged []span
	for i := 0; i < len(kept); i++ {
		s := kept[i]
		for size(s) < tiny && i+1 < len(kept) {
			n := kept[i+1]
			if size(s) > 300 && !s.auto { // a real section folded in keeps its name
				n.title = s.title + " & " + n.title
			}
			n.start, n.subs = s.start, append(append([]cut{}, s.subs...), n.subs...)
			s = n
			i++
		}
		if size(s) < tiny && len(merged) > 0 {
			prev := &merged[len(merged)-1]
			if size(s) > 300 && !s.auto && !prev.auto {
				prev.title += " & " + s.title
			}
			prev.end = s.end
			continue
		}
		merged = append(merged, s)
	}
	// 3. split huge spans by their sub-headings, else at paragraph breaks
	var final []span
	var split func(s span)
	split = func(s span) {
		if size(s) <= huge {
			final = append(final, s)
			return
		}
		var inside []cut
		for _, c := range s.subs {
			if c.line > s.start && c.line < s.end {
				inside = append(inside, c)
			}
		}
		if len(inside) == 0 {
			for i, p := range paragraphParts(d, s.start, s.end) {
				final = append(final, span{start: p[0], end: p[1], title: fmt.Sprintf("%s (part %d)", s.title, i+1), auto: s.auto})
			}
			return
		}
		pieces := []span{{start: s.start, end: inside[0].line, title: s.title, auto: s.auto}}
		for i, c := range inside {
			end := s.end
			if i+1 < len(inside) {
				end = inside[i+1].line
			}
			pieces = append(pieces, span{start: c.line, end: end, title: s.title + ": " + c.title, auto: s.auto, subs: c.subs})
		}
		for _, p := range mergeSmall(pieces, size) {
			split(p)
		}
	}
	for _, s := range merged {
		split(s)
	}

	var out []section
	for _, s := range final {
		txt := d.text(s.start, s.end)
		if len([]rune(txt)) < 200 {
			continue
		}
		out = append(out, section{Title: s.title, From: d.page[s.start], To: d.page[max(s.end-1, s.start)], Text: sampleText(txt, maxChars), Auto: s.auto})
	}
	return out
}

// mergeSmall folds pieces under the tiny threshold into their neighbour.
func mergeSmall(ps []span, size func(span) int) []span {
	var out []span
	for _, p := range ps {
		if n := len(out); n > 0 && size(out[n-1]) < tinySection {
			out[n-1].end = p.end
			out[n-1].subs = append(out[n-1].subs, p.subs...)
			continue
		}
		out = append(out, p)
	}
	if n := len(out); n > 1 && size(out[n-1]) < tinySection {
		out[n-2].end = out[n-1].end
		out = out[:n-1]
	}
	return out
}

// paragraphParts cuts lines [a,b) into parts of about partTarget characters, ending
// each part at the next blank line when one is near.
func paragraphParts(d *doc, a, b int) [][2]int {
	total := 0
	for i := a; i < b; i++ {
		total += len([]rune(d.lines[i])) + 1
	}
	n := max(2, int(math.Round(float64(total)/partTarget)))
	target := total / n
	var parts [][2]int
	start, acc := a, 0
	for i := a; i < b && len(parts) < n-1; i++ {
		acc += len([]rune(d.lines[i])) + 1
		if acc < target {
			continue
		}
		cutAt := i + 1
		for j := i + 1; j < b && j < i+40; j++ { // finish the paragraph
			if strings.TrimSpace(d.lines[j]) == "" {
				cutAt = j
				break
			}
		}
		parts = append(parts, [2]int{start, cutAt})
		start, acc, i = cutAt, 0, cutAt-1
	}
	return append(parts, [2]int{start, b})
}

// questionCount: about one question per 4,000 characters (~1.5 pages), 3 to 25.
func questionCount(text string) int {
	n := int(math.Round(float64(len([]rune(text))) / 4000))
	return min(max(n, 3), 25)
}

var chapterPrefix = regexp.MustCompile(`(?i)^chapter\s+[a-z-]+\s+(\d+)\.?\s+`)

// tidyTitle turns "CHAPTER ONE 1. TRUTH HURTS" into "Chapter 1: Truth Hurts".
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if t == "" {
		return "Untitled section"
	}
	if strings.ToUpper(t) == t && strings.ContainsFunc(t, unicode.IsLetter) { // ALL CAPS -> Title Case
		words := strings.Fields(strings.ToLower(t))
		for i, w := range words {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
		t = strings.Join(words, " ")
	}
	return chapterPrefix.ReplaceAllString(t, "Chapter $1: ")
}

func pdfPages(ctx context.Context, path string) int {
	out, err := exec.CommandContext(ctx, "pdfinfo", path).Output()
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(l, "Pages:"); ok {
			p, _ := strconv.Atoi(strings.TrimSpace(v))
			return p
		}
	}
	return 0
}

// sampleText keeps an oversized section under max runes by taking an even slice
// from each of 20 stretches, so questions still cover all of it.
func sampleText(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	const parts = 20
	step, take := len(r)/parts, max/parts
	var b strings.Builder
	for i := 0; i < parts; i++ {
		b.WriteString(string(r[i*step : i*step+take]))
		b.WriteString("\n[...]\n")
	}
	return b.String()
}
