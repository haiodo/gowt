// Package fixture is a package with no typed registration: the generator has nothing to write and
// fails instead of leaving an empty .d.ts.
package fixture

import (
	"encoding/json"

	"github.com/haiodo/gowt/webview"
)

// register uses the untyped Handle, whose arguments carry no signature the generator could read.
func register(w *webview.WebView) error {
	return w.Handle("ping", func(json.RawMessage) (any, error) { return nil, nil })
}
