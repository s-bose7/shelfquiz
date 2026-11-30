package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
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

type section struct {
	Title    string
	From, To int
	Text     string
	Auto     bool // title is a page range; the LLM names it
}

// questionCount: about one question per 4,000 characters (~1.5 pages), 5 to 25 per chapter.
func questionCount(text string) int {
	n := int(math.Round(float64(len([]rune(text))) / 4000))
	return min(max(n, 5), 25)
}

var skipTitle = regexp.MustCompile(`(?i)^\s*(cover|title page|copyright|(table of )?contents|dedication|epigraph|acknowledg|about the (author|publisher)|index|also by|praise for|(end)?notes|bibliography|references|further reading|sign up|newsletter)`)

const minChapterChars = 3000 // below this it is front/back matter, not a chapter

func splitBook(ctx context.Context, path string, pages, maxChars int) ([]section, error) {
	var raw []section
	for _, b := range chapterMarks(path, pages) {
		if !skipTitle.MatchString(b.Title) {
			raw = append(raw, b)
		}
	}
	if len(raw) < 2 { // no usable table of contents: fixed 25-page parts
		raw = raw[:0]
		for p := 1; p <= pages; p += 25 {
			to := min(p+24, pages)
			raw = append(raw, section{Title: fmt.Sprintf("Pages %d–%d", p, to), From: p, To: to, Auto: true})
		}
	}
	var out []section
	for _, s := range raw {
		txt, err := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-q", "-f", strconv.Itoa(s.From), "-l", strconv.Itoa(s.To), path, "-").Output()
		if err != nil {
			return nil, err
		}
		s.Text = strings.TrimSpace(string(txt))
		if len([]rune(s.Text)) < minChapterChars {
			continue
		}
		s.Text = sampleText(s.Text, maxChars)
		out = append(out, s)
	}
	return out, nil
}

// chapterMarks reads the PDF outline: top level, or one level down when the top
// level only holds a couple of "Part" entries. Page ranges run to the next entry.
func chapterMarks(path string, pages int) (out []section) {
	defer func() {
		if recover() != nil { // pdfcpu can panic on odd files; treat as "no outline"
			out = nil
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
	return marksToSections(bms, pages)
}

func marksToSections(bms []pdfcpu.Bookmark, lastPage int) []section {
	sort.SliceStable(bms, func(i, j int) bool { return bms[i].PageFrom < bms[j].PageFrom })
	var out []section
	for i, b := range bms {
		if b.PageFrom < 1 || (i > 0 && b.PageFrom == bms[i-1].PageFrom) {
			continue // unresolved page, or same page as the previous entry
		}
		to := lastPage
		for _, n := range bms[i+1:] {
			if n.PageFrom > b.PageFrom {
				to = n.PageFrom - 1
				break
			}
		}
		out = append(out, section{Title: tidyTitle(b.Title), From: b.PageFrom, To: max(to, b.PageFrom)})
	}
	return out
}

var chapterPrefix = regexp.MustCompile(`(?i)^chapter\s+[a-z-]+\s+(\d+)\.?\s+`)

// tidyTitle turns "CHAPTER ONE 1. TRUTH HURTS" into "Chapter 1: Truth Hurts".
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if t == "" {
		return "Untitled chapter"
	}
	if strings.ToUpper(t) == t { // ALL CAPS -> Title Case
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
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "Pages:"); ok {
			p, _ := strconv.Atoi(strings.TrimSpace(v))
			return p
		}
	}
	return 0
}

// sampleText keeps a very long chapter under max runes by taking an even slice from
// each of 20 stretches, so questions still cover all of it.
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
