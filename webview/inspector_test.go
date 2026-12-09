package webview

import (
	"errors"
	"strings"
	"testing"
)

// inspectorEngine records ShowInspector reaching the engine, which fakeEngine cannot: its embedded nil
// engine supplies no showInspector.
type inspectorEngine struct {
	fakeEngine
	showed bool
	err    error
}

func (e *inspectorEngine) showInspector() error {
	e.showed = true
	return e.err
}

func TestShowInspectorNeedsInspectable(t *testing.T) {
	eng := &inspectorEngine{}
	w := &WebView{e: eng}
	err := w.ShowInspector()
	if err == nil || !strings.Contains(err.Error(), "Options.Inspectable") {
		t.Fatalf("ShowInspector without Inspectable = %v, want an error naming Options.Inspectable", err)
	}
	if eng.showed {
		t.Error("ShowInspector reached the engine with Inspectable off")
	}
}

func TestShowInspectorReportsEngineError(t *testing.T) {
	engineErr := errors.New("engine said no")
	eng := &inspectorEngine{err: engineErr}
	w := &WebView{e: eng, inspectable: true}
	if err := w.ShowInspector(); err != engineErr {
		t.Errorf("ShowInspector = %v, want the error of the engine", err)
	}
	if !eng.showed {
		t.Error("ShowInspector did not reach the engine with Inspectable on")
	}
}
