package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

// para returns about n characters as 80-char lines with a blank line every 10 lines.
func para(n int) []string {
	var out []string
	for i := 0; i*81 < n; i++ {
		out = append(out, (fmt.Sprintf("line %d of a paragraph about the topic ", i) + strings.Repeat("x", 80))[:80])
		if i%10 == 9 {
			out = append(out, "")
		}
	}
	return out
}

func TestStripRunning(t *testing.T) {
	var pages [][]string
	for i := 1; i <= 6; i++ {
		pages = append(pages, []string{"Designing Data Systems", fmt.Sprintf("Body text about idea %c.", 'A'+i), "We discuss it at length here.", fmt.Sprintf("And conclude on point %c.", 'K'+i), fmt.Sprint(i)})
	}
	out := stripRunning(pages)
	for i, p := range out {
		got := strings.Join(p, "|")
		if strings.Contains(got, "Designing Data Systems") || strings.HasSuffix(got, "|"+fmt.Sprint(i+1)) {
			t.Fatalf("page %d kept header/footer: %q", i+1, got)
		}
		if !strings.Contains(got, "Body text") {
			t.Fatalf("page %d lost body: %q", i+1, got)
		}
	}
}

// doc of one line per paragraph, cut at the given lines with the given titles
func testDoc(sizes []int) (*doc, []cut) {
	var lines []string
	var cuts []cut
	for i, n := range sizes {
		cuts = append(cuts, cut{line: len(lines), title: fmt.Sprintf("Section %d", i+1)})
		lines = append(lines, fmt.Sprintf("Section %d", i+1))
		lines = append(lines, para(n)...)
	}
	return newDoc([][]string{lines}), cuts
}

func titles(ss []section) []string {
	var t []string
	for _, s := range ss {
		t = append(t, s.Title)
	}
	return t
}

func TestBalancing(t *testing.T) {
	// paper: tiny 1st section merges forward, tiny last merges backward, huge one is split
	d, cuts := testDoc([]int{1000, 10000, 150000, 9000, 500})
	got := titles(buildSections(d, spansFrom(d, cuts, "paper"), "paper", false, 600000))
	want := "Section 1 & Section 2|Section 3 (part 1)|Section 3 (part 2)|Section 3 (part 3)|Section 3 (part 4)|Section 4 & Section 5"
	if strings.Join(got, "|") != want {
		t.Fatalf("got %v", got)
	}
	// book chapters from an outline stay separate unless under ~2/3 page
	d, cuts = testDoc([]int{2000, 20000, 20000})
	if got := titles(buildSections(d, spansFrom(d, cuts, "book"), "book", true, 600000)); len(got) != 3 {
		t.Fatalf("book chapters merged: %v", got)
	}
	// no structure, short document: one section
	d, _ = testDoc([]int{3000})
	if got := buildSections(d, spansFrom(d, nil, "report"), "report", false, 600000); len(got) != 1 || !got[0].Auto {
		t.Fatalf("short doc: %+v", got)
	}
}

func TestSkipAndSubs(t *testing.T) {
	d, cuts := testDoc([]int{20000, 70000, 8000})
	cuts[2].title = "References"
	cuts[1].subs = []cut{{line: cuts[1].line + 1, title: "Too early"}} // inside the span start: ignored
	got := titles(buildSections(d, spansFrom(d, cuts, "paper"), "paper", false, 600000))
	if strings.Join(got, "|") != "Section 1|Section 2 (part 1)|Section 2 (part 2)" {
		t.Fatalf("got %v", got)
	}
}

func TestTextCutsAndClassify(t *testing.T) {
	d := newDoc([][]string{{"A Study of Things", "Abstract", "We study things.", "1 Introduction", "text", "2. Methods", "text", "1. buy milk.", "References"}})
	var got []string
	for _, c := range textCuts(d) {
		got = append(got, c.title)
	}
	if strings.Join(got, "|") != "Abstract|1 Introduction|2. Methods|References" {
		t.Fatalf("got %v", got)
	}
	if k := classify(d, false, textCuts(d)); k != "paper" {
		t.Fatalf("classify = %s", k)
	}
}

func TestTidyTitleAndCounts(t *testing.T) {
	for in, want := range map[string]string{
		"CHAPTER ONE 1. I SHOULD HAVE BEEN A STATISTIC": "Chapter 1: I Should Have Been A Statistic",
		"3.2  Results":                                  "3.2 Results",
	} {
		if got := tidyTitle(in); got != want {
			t.Errorf("tidyTitle(%q) = %q", in, got)
		}
	}
	for _, c := range []struct{ chars, want int }{{1000, 3}, {60000, 15}, {400000, 25}} {
		if got := questionCount(string(make([]rune, c.chars))); got != c.want {
			t.Errorf("%d chars: got %d want %d", c.chars, got, c.want)
		}
	}
	for _, s := range []string{"Copyright", "Contents", "Acknowledgments", "About the Author", "References", "7 References"} {
		if !skipTitle.MatchString(s) {
			t.Errorf("%q should be skipped", s)
		}
	}
	for _, s := range []string{"Introduction", "Chapter 1: Notes On Fear", "Preface", "Appendix A"} {
		if skipTitle.MatchString(s) {
			t.Errorf("%q should be kept", s)
		}
	}
}

// SPLIT_PDFS="a.pdf b.pdf" go test -run TestRealPDFs -v  prints how real files split.
func TestRealPDFs(t *testing.T) {
	files := strings.Fields(os.Getenv("SPLIT_PDFS"))
	if len(files) == 0 {
		t.Skip("set SPLIT_PDFS to run")
	}
	for _, f := range files {
		kind, secs, err := splitDocument(context.Background(), f, 600000)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("== %s: %s, %d sections", f, kind, len(secs))
		for _, s := range secs {
			t.Logf("   pp.%3d-%-3d %6d chars %2dq  %s%s", s.From, s.To, len([]rune(s.Text)), questionCount(s.Text), s.Title, map[bool]string{true: " (auto)"}[s.Auto])
		}
	}
}
