package main

import (
	"strings"
	"testing"

	"github.com/haiodo/gowt/qa"
)

func TestRenderDump(t *testing.T) {
	checked := true
	nodes := []qa.Node{
		{
			Class: "Shell", ID: "main", Text: "QA sample", Enabled: true, Visible: true,
			Children: []qa.Node{
				{Class: "Text", ID: "name", Value: "Ada", Enabled: true, Visible: true, Focused: true},
				{Class: "Table", Value: "0,2", Enabled: true, Visible: true, Selected: []int{0, 2},
					Children: []qa.Node{
						{Class: "TableItem", Text: "row", Enabled: true, Visible: true},
					}},
				{Class: "Button", ID: "a b", Text: "OK", Enabled: true, Visible: true, Checked: &checked},
			},
		},
	}
	want := `Shell#main "QA sample"
  Text#name value="Ada" [focused]
  Table value="0,2" [selected=0,2]
    TableItem "row"
  Button id="a b" "OK" [checked]
`
	if got := renderDump(nodes, 0); got != want {
		t.Errorf("renderDump:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderDumpTruncates(t *testing.T) {
	nodes := []qa.Node{
		{Class: "Shell", Enabled: true, Visible: true, Children: []qa.Node{
			{Class: "Text", Enabled: true, Visible: true},
			{Class: "Text", Enabled: true, Visible: true},
		}},
		{Class: "Shell", Enabled: true, Visible: true},
	}
	got := renderDump(nodes, 2)
	want := "Shell\n  Text\n… 2 more nodes not shown (raise max_nodes, 2 of 4 shown)\n"
	if got != want {
		t.Errorf("renderDump with a limit:\n%q\nwant:\n%q", got, want)
	}
}

func TestRenderDumpClipsValues(t *testing.T) {
	long := strings.Repeat("a", valueLimit+10)
	got := renderDump([]qa.Node{{Class: "Text", Value: long, Enabled: true, Visible: true}}, 0)
	want := "Text value=\"" + strings.Repeat("a", valueLimit) + "…\"\n"
	if got != want {
		t.Errorf("renderDump clipped value %q, want %q", got, want)
	}
}

func TestCountNodes(t *testing.T) {
	nodes := []qa.Node{
		{Class: "Shell", Children: []qa.Node{{Class: "Text"}, {Class: "Text", Children: []qa.Node{{Class: "Text"}}}}},
		{Class: "Shell"},
	}
	if got := countNodes(nodes); got != 5 {
		t.Errorf("countNodes = %d, want 5", got)
	}
}
