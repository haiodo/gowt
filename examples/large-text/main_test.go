package main

import (
	"strings"
	"testing"
)

func TestLargeDocument(t *testing.T) {
	doc := largeDocument(totalLines)
	if got := lineCount(doc); got != totalLines {
		t.Fatalf("lineCount = %d, want %d", got, totalLines)
	}
	if strings.HasSuffix(doc, "\n") {
		t.Fatal("document ends with a newline")
	}
	lines := strings.Split(doc, "\n")
	if !strings.HasPrefix(lines[0], "    1  ") {
		t.Errorf("first line = %q", lines[0])
	}
	if !strings.Contains(lines[totalLines-1], "строка 50000:") {
		t.Errorf("last line = %q", lines[totalLines-1])
	}
}

func TestLineCount(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"", 1},
		{"one", 1},
		{"one\ntwo", 2},
		{"one\ntwo\n", 3},
	}
	for _, tc := range cases {
		if got := lineCount(tc.text); got != tc.want {
			t.Errorf("lineCount(%q) = %d, want %d", tc.text, got, tc.want)
		}
	}
}

func TestLineOffset(t *testing.T) {
	doc := "alpha\nbeta\nгамма\ndelta"
	cases := []struct {
		line int
		want int
	}{
		{1, 0},
		{2, 6},
		{3, 11},
		{4, 17},
		{0, 0},
		{-3, 0},
		{99, 17},
	}
	for _, tc := range cases {
		if got := lineOffset(doc, tc.line); got != tc.want {
			t.Errorf("lineOffset(%d) = %d, want %d", tc.line, got, tc.want)
		}
	}
	for line := 1; line <= lineCount(doc); line++ {
		if got, want := lineIndex(doc, lineOffset(doc, line)), line-1; got != want {
			t.Errorf("lineIndex(lineOffset(%d)) = %d, want %d", line, got, want)
		}
	}
}

func TestLineIndex(t *testing.T) {
	doc := "alpha\nbeta\nгамма"
	cases := []struct {
		offset int
		want   int
	}{
		{0, 0},
		{5, 0},
		{6, 1},
		{10, 1},
		{11, 2},
		{999, 2},
	}
	for _, tc := range cases {
		if got := lineIndex(doc, tc.offset); got != tc.want {
			t.Errorf("lineIndex(%d) = %d, want %d", tc.offset, got, tc.want)
		}
	}
}

func TestParseLine(t *testing.T) {
	cases := []struct {
		text    string
		max     int
		want    int
		wantErr bool
	}{
		{"12", 50000, 12, false},
		{" 12 ", 50000, 12, false},
		{"1", 50000, 1, false},
		{"0", 50000, 1, false},
		{"-5", 50000, 1, false},
		{"50000", 50000, 50000, false},
		{"99999", 50000, 50000, false},
		{"", 50000, 0, true},
		{"   ", 50000, 0, true},
		{"abc", 50000, 0, true},
		{"12x", 50000, 0, true},
		{"3.5", 50000, 0, true},
	}
	for _, tc := range cases {
		got, err := parseLine(tc.text, tc.max)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseLine(%q) = %d, want an error", tc.text, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseLine(%q): %v", tc.text, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseLine(%q) = %d, want %d", tc.text, got, tc.want)
		}
	}
}
