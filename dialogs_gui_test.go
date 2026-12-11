package gowt

import (
	"encoding/json"
	"testing"
)

// Prompt in a QA build takes the scripted answer and shows nothing; Cancel stands for Esc and for
// closing the window, which both answer ok == false.
func TestPromptScripted(t *testing.T) {
	var asked []dialogCall
	askedN := 0
	saved, savedFailed := qaDialog, qaDialogFailed
	qaDialog = func(c dialogCall) (json.RawMessage, bool, bool) {
		asked = append(asked, c)
		askedN++
		if askedN == 2 {
			return nil, true, true
		}
		return json.RawMessage(`"typed"`), false, true
	}
	qaDialogFailed = func(msg string) { t.Error(msg) }
	t.Cleanup(func() { qaDialog, qaDialogFailed = saved, savedFailed })
	guiRun(t, func(app *App, w *Window) {
		if text, ok := w.Prompt(PromptData{Title: "Rename", Label: "New name", Initial: "old"}); !ok || text != "typed" {
			t.Errorf("accepted prompt: %q, %v", text, ok)
		}
		if text, ok := w.Prompt(PromptData{Title: "Key", Label: "Password", Password: true}); ok || text != "" {
			t.Errorf("cancelled prompt: %q, %v", text, ok)
		}
	})
	if len(asked) != 2 || asked[0].Kind != "prompt" || asked[0].Title != "Rename" ||
		asked[0].Message != "New name" || asked[0].Initial != "old" || asked[0].Password || asked[0].Multiline ||
		!asked[1].Password {
		t.Errorf("dialogs asked: %+v", asked)
	}
}
