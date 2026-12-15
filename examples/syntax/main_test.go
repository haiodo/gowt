package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/haiodo/gowt"
)

func findLine(t *testing.T, lines []string, want string) int {
	t.Helper()
	for i, line := range lines {
		if line == want {
			return i
		}
	}
	t.Fatalf("line not found: %q", want)
	return -1
}

func wantSpan(t *testing.T, spans []gowt.StyleSpan, start, length int, want gowt.TextStyle) {
	t.Helper()
	for _, sp := range spans {
		if sp.Start != start || sp.Length != length {
			continue
		}
		if sp.Style.Bold != want.Bold || sp.Style.Italic != want.Italic {
			t.Errorf("span %d:%d style flags = %+v, want %+v", start, length, sp.Style, want)
		}
		if sp.Style.Foreground == nil || want.Foreground == nil || *sp.Style.Foreground != *want.Foreground {
			t.Errorf("span %d:%d foreground = %v, want %v", start, length, sp.Style.Foreground, want.Foreground)
		}
		return
	}
	t.Errorf("no span at %d:%d in %+v", start, length, spans)
}

func TestHighlightSourceSample(t *testing.T) {
	lines, spans := highlightSource(sample)
	if got, want := len(lines), strings.Count(sample, "\n")+1; got != want {
		t.Fatalf("lines = %d, want %d", got, want)
	}
	if len(spans) != len(lines) {
		t.Fatalf("spans lines = %d, want %d", len(spans), len(lines))
	}
	for i, line := range lines {
		runes := utf8.RuneCountInString(line)
		for _, sp := range spans[i] {
			if sp.Start < 0 || sp.Length <= 0 || sp.Start+sp.Length > runes {
				t.Errorf("line %d span %d:%d out of %d runes", i+1, sp.Start, sp.Length, runes)
			}
		}
	}

	declLine := "func New(name string) *Greeter {"
	decl := findLine(t, lines, declLine)
	wantSpan(t, spans[decl], 0, 4, keywordStyle)
	wantSpan(t, spans[decl], utf8.RuneCountInString("func New(name "), 6, identStyle)
	wantSpan(t, spans[decl], utf8.RuneCountInString("func New(name string) *"), 7, identStyle)

	commentLine := "// New returns a Greeter with the given name."
	comment := findLine(t, lines, commentLine)
	wantSpan(t, spans[comment], 0, utf8.RuneCountInString(commentLine), commentStyle)

	strLine := "\t\treturn \"too many greetings\""
	str := findLine(t, lines, strLine)
	wantSpan(t, spans[str], 2, 6, keywordStyle)
	quoted := `"too many greetings"`
	wantSpan(t, spans[str], utf8.RuneCountInString("\t\treturn "), utf8.RuneCountInString(quoted), stringStyle)

	numLine := "\tif g.count > 10 {"
	num := findLine(t, lines, numLine)
	wantSpan(t, spans[num], 1, 2, keywordStyle)
	wantSpan(t, spans[num], utf8.RuneCountInString("\tif g.count > "), 2, numberStyle)

	unicodeLine := "\tmsg := \"世界: \" + g.Hello() // 3 greetings"
	uni := findLine(t, lines, unicodeLine)
	byteIdx := strings.Index(unicodeLine, "g.Hello")
	gStart := utf8.RuneCountInString(unicodeLine[:byteIdx])
	if gStart != 17 || byteIdx != 21 {
		t.Fatalf("test setup: gStart = %d, byte index = %d", gStart, byteIdx)
	}
	wantSpan(t, spans[uni], gStart, 1, identStyle)
	wantSpan(t, spans[uni], gStart+2, 5, identStyle)
	commentStart := utf8.RuneCountInString("\tmsg := \"世界: \" + g.Hello() ")
	wantSpan(t, spans[uni], commentStart, utf8.RuneCountInString("// 3 greetings"), commentStyle)
}

func TestHighlightSourceMultilineTokens(t *testing.T) {
	src := "/* one\n two */\nvar raw = `a\nb`\nfunc f() { n := 1.5 }"
	lines, spans := highlightSource(src)
	if len(lines) != 5 {
		t.Fatalf("lines = %d, want 5", len(lines))
	}
	wantSpan(t, spans[0], 0, 6, commentStyle)
	wantSpan(t, spans[1], 0, 7, commentStyle)
	wantSpan(t, spans[2], 0, 3, keywordStyle)
	wantSpan(t, spans[2], 10, 2, stringStyle)
	wantSpan(t, spans[3], 0, 2, stringStyle)
	wantSpan(t, spans[4], 0, 4, keywordStyle)
	wantSpan(t, spans[4], 16, 3, numberStyle)
}
