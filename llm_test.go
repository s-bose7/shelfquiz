package main

import "testing"

func TestParseQuiz(t *testing.T) {
	raw := "```json\n" + `{"quiz_title":" Storage ","questions":[
	 {"question":"What is a WAL?","options":["a","b","c","d"],"answer":1,"explanation":"x"},
	 {"question":"what is a wal?","options":["a","b","c","d"],"answer":1},
	 {"question":"Bad answer","options":["a","b","c","d"],"answer":4},
	 {"question":"Three options","options":["a","b","c"],"answer":0},
	 {"question":"Empty option","options":["a","","c","d"],"answer":0},
	 {"question":"Why LSM?","options":["a","b","c","d"],"answer":3}]}` + "\n```"
	q, err := parseQuiz(raw, 2)
	if err != nil {
		t.Fatal(err)
	}
	if q.Title != "Storage" || len(q.Questions) != 2 || q.Questions[1].Prompt != "Why LSM?" {
		t.Fatalf("got %+v", q)
	}
	if _, err := parseQuiz(raw, 10); err == nil {
		t.Fatal("expected error when fewer than half the questions are usable")
	}
	if _, err := parseQuiz("not json", 2); err == nil {
		t.Fatal("expected JSON error")
	}
}
