// Package fixture is the app tooling/gowttypes reads in its tests: the two typed commands of a page
// and the types they carry. It lives under testdata, so no build or test gate compiles it.
package fixture

import (
	"encoding/json"
	"time"

	"github.com/haiodo/gowt/webview"
)

// point is a nested struct: the generator writes it as an interface of its own.
type point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// shape is a saved shape: a nested struct, a pointer to one, a slice, raw bytes, raw JSON, a map, the
// two time types, a field without a tag, a field the page must not see and an unexported one.
type shape struct {
	Name   string          `json:"name"`
	Kind   string          `json:"kind,omitempty"`
	Size   *point          `json:"size"`
	Tags   []string        `json:"tags"`
	Blob   []byte          `json:"blob"`
	Raw    json.RawMessage `json:"raw"`
	Labels map[string]any  `json:"labels"`
	Saved  time.Time       `json:"saved"`
	Idle   time.Duration   `json:"idle"`
	Note   string          // no tag: the key is the field name
	Hidden string          `json:"-"`
	group  string          // unexported: not in the JSON
}

// saveRequest is the page's save call.
type saveRequest struct {
	Shape shape `json:"shape"`
}

// saveReply is what the page gets back.
type saveReply struct {
	Saved bool `json:"saved"`
}

// register registers the page's two commands: save takes an argument, recent takes none. The calls
// sit in a helper, the way an app usually registers its commands.
func register(w *webview.WebView) error {
	save := func(req saveRequest) (saveReply, error) {
		return saveReply{Saved: req.Shape.Name != ""}, nil
	}
	if err := webview.Handle(w, "save", save); err != nil {
		return err
	}
	return webview.Handle[struct{}, []string](w, "recent", func(struct{}) ([]string, error) {
		return []string{"welcome"}, nil
	})
}
