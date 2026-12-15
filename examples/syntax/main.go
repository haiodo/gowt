// Command syntax highlights Go source code in a StyledText: comments, strings, keywords, numbers and types.
package main

import (
	"go/scanner"
	"go/token"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/haiodo/gowt"
)

const sample = `// Command greet prints greetings in several languages.
package main

import (
	"fmt"
	"strings"
	"time"
)

// version is the greeting format version; 2 is current.
const version = 2

// Greeter holds the state of one greeting session.
type Greeter struct {
	name  string
	count int
}

// New returns a Greeter with the given name.
func New(name string) *Greeter {
	return &Greeter{name: strings.TrimSpace(name)}
}

// Hello greets the user in Russian: "Привет!".
func (g *Greeter) Hello() string {
	g.count++
	if g.count > 10 {
		return "too many greetings"
	}
	return fmt.Sprintf("Привет, %s! #%d", g.name, g.count)
}

func main() {
	g := New("世界")
	start := time.Now()
	msg := "世界: " + g.Hello() // 3 greetings
	for i := 0; i < 3; i++ {
		fmt.Println(msg, i, start.Second())
	}
}
`

type tokenKind int

const (
	kindKeyword tokenKind = iota + 1
	kindString
	kindComment
	kindNumber
	kindIdent
)

var (
	keywordStyle = gowt.TextStyle{Foreground: &gowt.RGB{R: 150, G: 30, B: 130}, Bold: true}
	stringStyle  = gowt.TextStyle{Foreground: &gowt.RGB{R: 190, G: 60, B: 40}}
	commentStyle = gowt.TextStyle{Foreground: &gowt.RGB{R: 90, G: 120, B: 90}, Italic: true}
	numberStyle  = gowt.TextStyle{Foreground: &gowt.RGB{R: 30, G: 70, B: 200}}
	identStyle   = gowt.TextStyle{Foreground: &gowt.RGB{R: 10, G: 110, B: 110}}
)

func styleFor(kind tokenKind) *gowt.TextStyle {
	switch kind {
	case kindKeyword:
		return &keywordStyle
	case kindString:
		return &stringStyle
	case kindComment:
		return &commentStyle
	case kindNumber:
		return &numberStyle
	case kindIdent:
		return &identStyle
	}
	return nil
}

func kindOf(tok token.Token) tokenKind {
	switch {
	case tok == token.COMMENT:
		return kindComment
	case tok == token.STRING || tok == token.CHAR:
		return kindString
	case tok == token.INT || tok == token.FLOAT || tok == token.IMAG:
		return kindNumber
	case tok.IsKeyword():
		return kindKeyword
	case tok == token.IDENT:
		return kindIdent
	}
	return 0
}

func highlightSource(src string) ([]string, [][]gowt.StyleSpan) {
	lines := strings.Split(src, "\n")
	spans := make([][]gowt.StyleSpan, len(lines))
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		kind := kindOf(tok)
		if kind == 0 {
			continue
		}
		if lit == "" {
			lit = tok.String()
		}
		addSpans(lines, spans, fset.Position(pos), lit, *styleFor(kind))
	}
	return lines, spans
}

func addSpans(lines []string, spans [][]gowt.StyleSpan, pos token.Position, text string, style gowt.TextStyle) {
	lineIdx := pos.Line - 1
	col := pos.Column - 1
	for i, part := range strings.Split(text, "\n") {
		if lineIdx >= len(lines) {
			break
		}
		if part != "" {
			start := col
			if i > 0 {
				start = 0
			}
			start = min(start, len(lines[lineIdx]))
			spans[lineIdx] = append(spans[lineIdx], gowt.StyleSpan{
				Start:  utf8.RuneCountInString(lines[lineIdx][:start]),
				Length: utf8.RuneCountInString(part),
				Style:  style,
			})
		}
		lineIdx++
		col = 0
	}
}

func main() {
	lines, spans := highlightSource(sample)
	byLine := make(map[string][]gowt.StyleSpan, len(lines))
	for i, line := range lines {
		byLine[line] = spans[i]
	}
	err := gowt.Run(func(app *gowt.App) {
		w := app.Window("syntax highlight",
			gowt.StyledText(gowt.LineNumbers(), gowt.Scrollbars(), gowt.Border(), gowt.Grow(),
				gowt.Typeface(gowt.Type.Mono),
				gowt.Init(func(ed *gowt.StyledTextView) {
					ed.SetTabs(4)
					ed.SetText(sample)
					// OnStyle gets only the line text, so the precomputed spans are keyed by it.
					ed.OnStyle(func(line string) []gowt.StyleSpan {
						return byLine[line]
					})
				})))
		w.SetSize(760, 560)
		w.Show()
	})
	if err != nil {
		log.Fatal(err)
	}
}
