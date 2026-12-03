//go:build gowtqa

package qa

import (
	"encoding/json"
	"testing"

	"github.com/haiodo/gowt/internal/qatree"
)

// The head of serve without the server: a request that decodes must not panic in the handlers that
// parse Args before they reach the UI, and a bad one must be an error rather than a crash.
func FuzzRequestDecode(f *testing.F) {
	for _, s := range []string{
		`{"id":1,"cmd":"ping"}`,
		`{"id":2,"cmd":"find","args":{"id":"a"}}`,
		`{"id":3,"cmd":"find","args":[1]}`,
		`{"id":4,"cmd":"settle","args":{"timeout_ms":10}}`,
		`{"id":5,"cmd":"state","args":{"window":0}}`,
		`{"cmd":"","args":null}`, `{}`, `null`, `[]`, `{"id":1e999,"cmd":"quit"}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var req request
		if err := json.Unmarshal(b, &req); err != nil {
			return
		}
		if a, err := NewArgs(req.Args); err == nil {
			for _, k := range fuzzArgsKeys {
				a.Has(k)
				a.String(k)
				a.Int(k)
			}
		}
		// run's two commands that read Args themselves; the rest only read it after the UI answers.
		switch req.Cmd {
		case "find":
			var sel qatree.Selector
			_ = json.Unmarshal(req.Args, &sel)
		case "settle":
			var a struct {
				TimeoutMS int `json:"timeout_ms"`
			}
			if len(req.Args) > 0 {
				_ = json.Unmarshal(req.Args, &a)
			}
		}
	})
}
