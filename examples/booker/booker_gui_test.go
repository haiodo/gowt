package main

import (
	"os"
	"testing"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/internal/qatree"
	"github.com/haiodo/gowt/swt"
)

var mainq = make(chan func())

func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainq:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func TestBookingGeometry(t *testing.T) {
	if os.Getenv("GOWT_GUI_TEST") == "" {
		t.Skip("set GOWT_GUI_TEST=1")
	}
	done := make(chan struct{})
	mainq <- func() {
		defer close(done)
		if err := gowt.Run(func(app *gowt.App) {
			w := app.Window("Flight booker")
			w.Add(booker(app, w))
			w.Show()
			app.Async(func() {
				defer w.Close()
				initial := w.Unwrap().GetSize()
				w.Unwrap().SetSize(212, initial.Y)
				for i, message := range []string{
					"You have booked a one-way flight on 27.03.2014.",
					"You have booked a return flight on 27.03.2014 and 27.03.2014.",
				} {
					if i == 1 {
						if err := qatree.Act(app.Unwrap(), qatree.Selector{Class: "Combo"}, "select", []byte(`{"index":1}`)); err != nil {
							t.Error(err)
							return
						}
					}
					if err := qatree.Act(app.Unwrap(), qatree.Selector{Class: "Button", Text: "Book"}, "click", nil); err != nil {
						t.Error(err)
						return
					}
					app.Flush()
					if size := w.Unwrap().GetSize(); size.X != 212 {
						t.Errorf("window width changed: got %d, want 212", size.X)
					}
					shell, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "Shell"})
					label, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "Label", Text: message})
					combo, _ := qatree.Find(app.Unwrap(), qatree.Selector{Class: "Combo"})
					if len(shell) != 1 || len(label) != 1 || len(combo) != 1 {
						t.Errorf("missing controls: shell %d, label %d, combo %d", len(shell), len(label), len(combo))
						return
					}
					for _, n := range []qatree.Node{label[0], combo[0]} {
						b := n.Bounds
						if b[0] < 0 || b[1] < 0 || b[0]+b[2] > shell[0].Bounds[2] || b[1]+b[3] > shell[0].Bounds[3] {
							t.Errorf("%s outside window: %v, window %v", n.Class, b, shell[0].Bounds)
						}
					}
					panel := w.Unwrap().GetChildren()[0].Impl().(*swt.Composite)
					children := panel.GetChildren()
					control := children[len(children)-1].Impl().(*swt.Label)
					required := control.ComputeSize(int32(label[0].Bounds[2]), swt.DEFAULT)
					if int(required.Y) > label[0].Bounds[3] {
						t.Errorf("message clipped: bounds %v, required height %d", label[0].Bounds, required.Y)
					}
				}
				w.Unwrap().SetSize(480, 500)
				if err := qatree.Act(app.Unwrap(), qatree.Selector{Class: "Combo"}, "select", []byte(`{"index":0}`)); err != nil {
					t.Error(err)
					return
				}
				if err := qatree.Act(app.Unwrap(), qatree.Selector{Class: "Button", Text: "Book"}, "click", nil); err != nil {
					t.Error(err)
					return
				}
				if size := w.Unwrap().GetSize(); size.X != 480 || size.Y != 500 {
					t.Errorf("resized window changed: got %v, want 480x500", size)
				}
			})
		}); err != nil {
			t.Error(err)
		}
	}
	<-done
}
