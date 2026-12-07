//go:build gowtqa

package qa

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// syncHost is a Host whose UI thread is the test goroutine: Sync runs f at once.
func syncHost() Host { return Host{Sync: func(f func()) { f() }} }

// GOWT_QA_SNAPSHOT names a file whose document the app applies once at startup.
func TestRestoreOnStart(t *testing.T) {
	doc := []byte(`{"stores":{"theme":"dark"},"remembered":{}}`)
	path := filepath.Join(t.TempDir(), "snap.json")
	if err := os.WriteFile(path, doc, 0o600); err != nil {
		t.Fatal(err)
	}
	var got []byte
	h := syncHost()
	h.Restore = func(b []byte) error { got = b; return nil }
	t.Setenv(EnvSnapshot, path)

	restoreOnStart(h)
	if !bytes.Equal(got, doc) {
		t.Fatalf("restored %s, want %s", got, doc)
	}
}

// Without the variable the app starts as usual.
func TestRestoreOnStartUnset(t *testing.T) {
	called := false
	h := syncHost()
	h.Restore = func([]byte) error { called = true; return nil }
	t.Setenv(EnvSnapshot, "")

	restoreOnStart(h)
	if called {
		t.Fatal("restoreOnStart restored without " + EnvSnapshot)
	}
}

// A missing file is a warning in the app's log: the app starts as usual.
func TestRestoreOnStartMissingFile(t *testing.T) {
	called := false
	h := syncHost()
	h.Restore = func([]byte) error { called = true; return nil }
	t.Setenv(EnvSnapshot, filepath.Join(t.TempDir(), "absent.json"))

	restoreOnStart(h)
	if called {
		t.Fatal("restoreOnStart restored a missing file")
	}
}

// A document the app cannot apply is a warning too: no panic, the app keeps its state.
func TestRestoreOnStartBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := syncHost()
	h.Restore = func([]byte) error { return errors.New("snapshot: unexpected end of JSON input") }
	t.Setenv(EnvSnapshot, path)

	restoreOnStart(h) // must not panic or fail the start
}

// The snapshot command answers with the document; a key that fails to encode is only logged, so the
// command still answers. The answer carries the document as a JSON object, not a base64 string.
func TestSnapshotCommand(t *testing.T) {
	doc := []byte(`{"stores":{"theme":"dark"},"remembered":{}}`)
	var snapErr error
	h := syncHost()
	h.Snapshot = func() ([]byte, error) { return doc, snapErr }
	s := &server{h: h}

	v, err := s.run(request{Cmd: "snapshot"})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	raw, ok := v.(json.RawMessage)
	if !ok || !bytes.Equal(raw, doc) {
		t.Fatalf("snapshot = %#v, want the document %s", v, doc)
	}
	b, err := json.Marshal(response{ID: 1, OK: true, Result: raw})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, doc) {
		t.Fatalf("the answer %s does not carry the document %s", b, doc)
	}

	snapErr = errors.New("store theme: boom")
	v, err = s.run(request{Cmd: "snapshot"})
	if err != nil {
		t.Fatalf("snapshot with a bad key: %v", err)
	}
	if raw, ok := v.(json.RawMessage); !ok || !bytes.Equal(raw, doc) {
		t.Fatalf("snapshot with a bad key = %#v, want the rest of the document %s", v, doc)
	}
}

// The restore command passes the request's arguments to the app as the document; the keys it could
// not apply come back joined in the error, and a request without a document is refused.
func TestRestoreCommand(t *testing.T) {
	doc := []byte(`{"stores":{"theme":"dark"},"remembered":{}}`)
	var restored []byte
	applyErr := error(nil)
	h := syncHost()
	h.Restore = func(b []byte) error { restored = append([]byte(nil), b...); return applyErr }
	s := &server{h: h}

	if _, err := s.run(request{Cmd: "restore", Args: doc}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !bytes.Equal(restored, doc) {
		t.Fatalf("restored %s, want %s", restored, doc)
	}

	if _, err := s.run(request{Cmd: "restore"}); err == nil {
		t.Fatal("restore without a document succeeded")
	}

	applyErr = errors.New("remembered: no window 3")
	_, err := s.run(request{Cmd: "restore", Args: doc})
	if !errors.Is(err, applyErr) {
		t.Fatalf("restore with a bad key = %v, want %v among the errors", err, applyErr)
	}
}

// An app that fills no snapshot functions says so instead of answering a half-empty result.
func TestSnapshotRestoreWithoutHost(t *testing.T) {
	s := &server{h: syncHost()}
	if _, err := s.run(request{Cmd: "snapshot"}); err == nil {
		t.Fatal("snapshot without Host.Snapshot succeeded")
	}
	if _, err := s.run(request{Cmd: "restore", Args: []byte(`{}`)}); err == nil {
		t.Fatal("restore without Host.Restore succeeded")
	}
}
