package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/haiodo/gowt/qa"
)

// defaultMaxNodes caps the dump of a window, so a snapshot of a large app stays readable. A tool
// call sets max_nodes to raise or lower it.
const defaultMaxNodes = 200

// valueLimit clips one value: a table row carries its other cells, and a message field its text.
const valueLimit = 80

// renderDump renders the control tree the "dump" command returns as one indented line per node:
// class, #id, text, value, then the state flags in brackets. Nodes below maxNodes are left out and
// counted in the last line.
func renderDump(nodes []qa.Node, maxNodes int) string {
	if maxNodes <= 0 {
		maxNodes = defaultMaxNodes
	}
	var b strings.Builder
	shown := 0
	var walk func(n qa.Node, depth int)
	walk = func(n qa.Node, depth int) {
		if shown >= maxNodes {
			return
		}
		shown++
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(n.Class)
		writeID(&b, n.ID)
		if n.Text != "" {
			fmt.Fprintf(&b, " %q", clip(n.Text, valueLimit))
		}
		if n.Value != "" {
			fmt.Fprintf(&b, " value=%q", clip(n.Value, valueLimit))
		}
		var flags []string
		if !n.Enabled {
			flags = append(flags, "disabled")
		}
		if !n.Visible {
			flags = append(flags, "hidden")
		}
		if n.Focused {
			flags = append(flags, "focused")
		}
		if n.Checked != nil {
			if *n.Checked {
				flags = append(flags, "checked")
			} else {
				flags = append(flags, "unchecked")
			}
		}
		if len(n.Selected) > 0 {
			cells := make([]string, len(n.Selected))
			for i, v := range n.Selected {
				cells[i] = fmt.Sprint(v)
			}
			flags = append(flags, "selected="+strings.Join(cells, ","))
		}
		if len(flags) > 0 {
			b.WriteString(" [" + strings.Join(flags, " ") + "]")
		}
		b.WriteString("\n")
		for _, c := range n.Children {
			if shown >= maxNodes {
				break
			}
			walk(c, depth+1)
		}
	}
	for _, n := range nodes {
		if shown >= maxNodes {
			break
		}
		walk(n, 0)
	}
	if total := countNodes(nodes); total > shown {
		fmt.Fprintf(&b, "… %d more nodes not shown (raise max_nodes, %d of %d shown)\n", total-shown, shown, total)
	}
	return b.String()
}

// writeID appends the id as #id, the form a selector copies, or as id="a b" when it has spaces.
func writeID(b *strings.Builder, id string) {
	if id == "" {
		return
	}
	if strings.ContainsAny(id, " \t\"") {
		fmt.Fprintf(b, " id=%q", id)
		return
	}
	b.WriteString("#" + id)
}

// countNodes counts the nodes of every window, shown or not.
func countNodes(nodes []qa.Node) int {
	n := 0
	for _, node := range nodes {
		n += 1 + countNodes(node.Children)
	}
	return n
}

// clip shortens s to limit runes, marking the cut.
func clip(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}
