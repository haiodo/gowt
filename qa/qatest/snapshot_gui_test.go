package qatest_test

import (
	"encoding/json"
	"testing"

	"github.com/haiodo/gowt/qa/qatest"
)

// A snapshot taken from the live app holds its stores, the restore command puts them back, and
// qatest.StartFrom starts the app from the snapshot instead of the app's "reset" handler; a restart
// per test applies it again, so the context stays.
func TestSnapshotAndStartFrom(t *testing.T) {
	guiOnly(t)
	app := qatest.App(t)
	app.State("add", "n", 3)
	app.Settle()
	snap := app.Snapshot()

	var doc struct {
		Stores map[string]json.RawMessage `json:"stores"`
	}
	if err := json.Unmarshal(snap, &doc); err != nil {
		t.Fatalf("the snapshot is not a document: %v\n%s", err, snap)
	}
	if got := string(doc.Stores["fixture.clicks"]); got != "3" {
		t.Fatalf("the snapshot holds %s for fixture.clicks, want 3\n%s", got, snap)
	}

	app.State("add", "n", 2)
	app.Settle()
	if got := string(app.State("get")); got != "5" {
		t.Fatalf("before restore: %s", got)
	}
	if _, err := app.Call("restore", json.RawMessage(snap)); err != nil {
		t.Fatalf("restore: %v", err)
	}
	app.Settle()
	if got := string(app.State("get")); got != "3" {
		t.Fatalf("after restore: %s, want 3", got)
	}

	// The next process starts from the snapshot; the "reset" handler would give 0.
	t.Cleanup(func() { qatest.StartFrom = nil })
	qatest.StartFrom = snap
	app = qatest.App(t)
	if got := string(app.State("get")); got != "3" {
		t.Fatalf("the app started with %s, want the snapshot's 3", got)
	}

	// RestartPerTest stops and starts the app again; the snapshot applies again, so the context stays.
	qatest.RestartPerTest = true
	t.Cleanup(func() { qatest.RestartPerTest = false })
	app = qatest.App(t)
	if got := string(app.State("get")); got != "3" {
		t.Fatalf("after a restart with the snapshot: %s, want 3", got)
	}
}
