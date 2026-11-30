package main

import (
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
)

func TestMarksToSections(t *testing.T) {
	got := marksToSections([]pdfcpu.Bookmark{
		{Title: "CHAPTER TWO 2. TRUTH HURTS", PageFrom: 33},
		{Title: "INTRODUCTION", PageFrom: 6},
		{Title: "Same page dup", PageFrom: 33},
		{Title: "CHAPTER ONE 1. I SHOULD HAVE BEEN A STATISTIC", PageFrom: 9},
		{Title: "Unresolved", PageFrom: 0},
	}, 60)
	want := []section{{"Introduction", 6, 8, "", false}, {"Chapter 1: I Should Have Been A Statistic", 9, 32, "", false}, {"Chapter 2: Truth Hurts", 33, 60, "", false}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("section %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestQuestionCount(t *testing.T) {
	for _, c := range []struct{ chars, want int }{{1000, 5}, {60000, 15}, {400000, 25}} {
		if got := questionCount(string(make([]rune, c.chars))); got != c.want {
			t.Errorf("%d chars: got %d want %d", c.chars, got, c.want)
		}
	}
}

func TestSkipTitle(t *testing.T) {
	for _, s := range []string{"Copyright", "Contents", "Acknowledgments", "About the Author", "Notes"} {
		if !skipTitle.MatchString(s) {
			t.Errorf("%q should be skipped", s)
		}
	}
	for _, s := range []string{"Introduction", "Chapter One 1. Notes On Fear", "Preface"} {
		if skipTitle.MatchString(s) {
			t.Errorf("%q should be kept", s)
		}
	}
}
