package main

import (
	"reflect"
	"testing"

	"github.com/haiodo/gowt/webview"
)

// TestWebviewPath keeps webviewPath, which the generator matches registrations against, on the
// package that holds Handle.
func TestWebviewPath(t *testing.T) {
	if got := reflect.TypeOf((*webview.WebView)(nil)).Elem().PkgPath(); got != webviewPath {
		t.Fatalf("webviewPath = %q, the package is %q", webviewPath, got)
	}
}
