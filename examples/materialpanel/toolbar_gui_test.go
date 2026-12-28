package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/qatest"
)

func TestMain(m *testing.M) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		os.Exit(m.Run())
	}
	if bin := os.Getenv("GOWT_QA_APP"); bin != "" {
		qatest.Main(m, bin)
	}
	// go test removes the directory containing its own executable.
	bin := filepath.Join(filepath.Dir(os.Args[0]), "materialpanel-app.exe")
	if out, err := exec.Command("go", "build", "-tags", "gowtqa", "-o", bin, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	qatest.Main(m, bin)
}

func TestToolbarInsideCards(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	app := qatest.App(t)
	app.Settle()
	node := func(id string) qa.Node {
		t.Helper()
		return app.Find(qa.ID(id)).Node()
	}
	inHeader := func(id, headerID, cardID string) {
		t.Helper()
		button, header, card := node(id), node(headerID), node(cardID)
		b, h, c := button.Bounds, header.Bounds, card.Bounds
		y := b[1] + b[3]/2
		fitsVertically := b[1] >= c[1] && b[1]+b[3] <= c[1]+c[3]
		if runtime.GOOS == "darwin" && button.Class == "ToolItem" {
			// AppKit includes its titlebar tracking area in the item bounds.
			fitsVertically = y >= c[1] && y < c[1]+c[3]
		}
		if !button.Visible || b[2] <= 0 || b[3] <= 0 || b[0] < c[0] || b[0]+b[2] > c[0]+c[2] ||
			!fitsVertically || y < h[1] || y >= h[1]+h[3] {
			t.Fatalf("%s %v outside %s %v in %s %v", id, b, headerID, h, cardID, c)
		}
	}
	for _, mode := range []string{"light", "dark"} {
		app.State("appearance", "mode", mode)
		app.Settle()
		inHeader("reset-server", "canvas-drag", "canvas-card")
		inHeader("toggle-code", "canvas-drag", "canvas-card")
		inHeader("toggle-inspector", "inspector-drag", "inspector-card")
		title := node("document-title")
		if title.Text != "Diagram" || len(app.Find(qa.Text("Diagram")).Nodes()) != 2 {
			t.Fatalf("expected one document label and the window titled Diagram")
		}
		inHeader("document-title", "canvas-drag", "canvas-card")
		app.Shot("materialpanel-" + mode)
	}
	app.Find(qa.ID("toggle-inspector")).Click()
	inHeader("toggle-inspector", "canvas-drag", "canvas-card")
	app.Find(qa.ID("toggle-inspector")).Click()
	inHeader("toggle-inspector", "inspector-drag", "inspector-card")
	app.Find(qa.ID("toggle-sidebar")).Click()
	inHeader("toggle-sidebar", "canvas-drag", "canvas-card")
	title, toggle := node("document-title").Bounds, node("toggle-sidebar").Bounds
	if title[0] < toggle[0]+toggle[2] {
		t.Fatalf("document title %v overlaps sidebar toggle %v", title, toggle)
	}
	app.Shot("materialpanel-sidebar-hidden")
	app.Find(qa.ID("toggle-sidebar")).Click()
	caption := app.Find(qa.ID("code-card"))
	if !caption.Node().Visible {
		t.Fatal("Code is hidden before clicking its toggle")
	}
	app.Find(qa.ID("toggle-code")).Click()
	if caption.Exists() && caption.Node().Visible {
		t.Fatal("Code is visible after clicking its toggle")
	}
	app.Find(qa.ID("toggle-code")).Click()
	if !caption.Node().Visible {
		t.Fatal("Code did not return after clicking its toggle")
	}
}
