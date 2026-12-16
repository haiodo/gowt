// Command large-text opens a large generated document in a StyledText and jumps to a line number.
package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/rx"
)

const totalLines = 50000

func main() {
	doc := largeDocument(totalLines)
	err := gowt.Run(func(app *gowt.App) {
		status := rx.New("")
		var ed *gowt.StyledTextView
		var field *gowt.TextView

		caret := func(offset int) {
			line := lineIndex(doc, offset) + 1
			col := offset - lineOffset(doc, line) + 1
			status.Set(fmt.Sprintf("%d lines - caret %d:%d", lineCount(doc), line, col))
		}
		jump := func() {
			line, err := parseLine(field.Text(), lineCount(doc))
			if err != nil {
				status.Set(err.Error())
				return
			}
			offset := lineOffset(doc, line)
			ed.SetSelection(offset, 0)
			ed.Reveal()
			caret(offset)
		}

		w := app.Window("large text")
		w.Add(
			gowt.HBox(gowt.GrowX(), gowt.Gap(gowt.Spacing.SM),
				gowt.Label("Line:", gowt.Place(gowt.AlignStart, gowt.AlignCenter)),
				gowt.Text(gowt.Border(), gowt.Size(90, 0), gowt.Hint("1"), gowt.Focused(),
					gowt.Ref(&field), gowt.OnActivate(jump), gowt.Place(gowt.AlignStart, gowt.AlignCenter)),
				gowt.Button("Go", gowt.Size(0, 32), gowt.OnClick(jump), gowt.Place(gowt.AlignStart, gowt.AlignCenter)),
				gowt.Label("", gowt.BindText(status), gowt.Typeface(gowt.Type.Caption),
					gowt.Place(gowt.AlignStart, gowt.AlignCenter))),
			gowt.StyledText(gowt.Scrollbars(), gowt.LineNumbers(), gowt.Border(), gowt.Grow(),
				gowt.Ref(&ed),
				gowt.Init(func(ed *gowt.StyledTextView) {
					ed.SetFont(gowt.Type.Mono)
					ed.SetText(doc)
					ed.OnCaret(caret)
					caret(0)
				})))
		w.SetSize(820, 600)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}

// largeDocument builds n code-like lines, each with its number, without a literal of that size.
func largeDocument(n int) string {
	var b strings.Builder
	b.Grow(n * 72)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%5d  // строка %d: the quick brown fox jumps over 13 lazy dogs\n", i, i)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// lineCount counts the lines as StyledText does: one more than the newlines, so a trailing newline
// ends an empty last line.
func lineCount(text string) int { return strings.Count(text, "\n") + 1 }

// lineOffset returns the rune offset where the 1-based line starts, clamped to the document.
func lineOffset(text string, line int) int {
	if line < 1 {
		line = 1
	}
	if n := lineCount(text); line > n {
		line = n
	}
	start := 0
	for seen := 1; seen < line; seen++ {
		start += strings.IndexByte(text[start:], '\n') + 1
	}
	return utf8.RuneCountInString(text[:start])
}

// lineIndex returns the 0-based line that holds the rune offset.
func lineIndex(text string, offset int) int {
	line, i := 0, 0
	for _, r := range text {
		if i >= offset {
			break
		}
		if r == '\n' {
			line++
		}
		i++
	}
	return line
}

// parseLine reads a 1-based line number from the field and clamps it to [1, max].
func parseLine(s string, max int) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("enter a line number")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("not a line number: %q", s)
	}
	if n < 1 {
		n = 1
	}
	if max > 0 && n > max {
		n = max
	}
	return n, nil
}
