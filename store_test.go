package gowt

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/haiodo/gowt/rx"
)

// declare makes a store for one test and takes it out of the package registry afterwards, so a
// snapshot of another test does not carry it.
func declare[T any](t *testing.T, name string, v T) *Store[T] {
	t.Helper()
	s := NewStore(name, v)
	t.Cleanup(func() {
		storeMu.Lock()
		delete(stores, name)
		storeMu.Unlock()
	})
	return s
}

func snapshotOf(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	var snap map[string]json.RawMessage
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("snapshot is not a JSON object: %v in %q", err, data)
	}
	return snap
}

func TestStoreSnapshotRestore(t *testing.T) {
	theme := declare(t, "test.store.theme", "light")
	zoom := declare(t, "test.store.zoom", 2)
	var _ rx.Reader[string] = theme // Watch takes the store itself
	_ = Bind(zoom.State)            // and Bind takes its state

	if theme.Name() != "test.store.theme" || zoom.Name() != "test.store.zoom" {
		t.Errorf("names %q %q", theme.Name(), zoom.Name())
	}
	theme.Set("dark")
	zoom.Set(5)
	data, err := SnapshotStores()
	if err != nil {
		t.Fatalf("SnapshotStores: %v", err)
	}
	snap := snapshotOf(t, data)
	if got := string(snap["test.store.theme"]); got != `"dark"` {
		t.Errorf("theme in the snapshot: %q", got)
	}
	if got := string(snap["test.store.zoom"]); got != "5" {
		t.Errorf("zoom in the snapshot: %q", got)
	}

	theme.Set("light")
	zoom.Set(1)
	if err := RestoreStores(data); err != nil {
		t.Fatalf("RestoreStores: %v", err)
	}
	if theme.Peek() != "dark" || zoom.Peek() != 5 {
		t.Errorf("restored %q %d, want dark 5", theme.Peek(), zoom.Peek())
	}
}

// An effect sees a Set of a comparable value only when the value really changed, as with rx.New.
func TestStoreEquality(t *testing.T) {
	n := declare(t, "test.store.eq", 1)
	runs := 0
	stop := rx.Effect(func() { n.Get(); runs++ })
	defer stop()
	n.Set(1)
	rx.Flush()
	if runs != 1 {
		t.Errorf("an equal Set reran the effect: %d runs", runs)
	}
	n.Set(2)
	rx.Flush()
	if runs != 2 || n.Peek() != 2 {
		t.Errorf("after a real Set: %d runs, %d", runs, n.Peek())
	}
}

// A value JSON cannot carry leaves the snapshot of the other stores alone.
// A store of an interface type may hold a slice: a Set of it must not panic on the equality check.
func TestStoreUncomparable(t *testing.T) {
	anyStore := NewStore[any]("test.store.any", []int{1, 2})
	t.Cleanup(func() {
		storeMu.Lock()
		delete(stores, "test.store.any")
		storeMu.Unlock()
	})
	anyStore.Set([]int{1, 2})
	if got, ok := anyStore.Peek().([]int); !ok || len(got) != 2 {
		t.Errorf("peek after Set: %v", anyStore.Peek())
	}
}

func TestStoreSnapshotBadValue(t *testing.T) {
	good := declare(t, "test.store.good", "ok")
	declare(t, "test.store.bad", make(chan int))

	data, err := SnapshotStores()
	if err == nil || !strings.Contains(err.Error(), `"test.store.bad"`) {
		t.Fatalf("SnapshotStores error: %v", err)
	}
	snap := snapshotOf(t, data)
	if _, ok := snap["test.store.bad"]; ok {
		t.Error("the unsnapshottable store is in the snapshot")
	}
	if got := string(snap["test.store.good"]); got != `"ok"` {
		t.Errorf("good store in the snapshot: %q", got)
	}

	good.Set("changed")
	if err := RestoreStores(data); err != nil {
		t.Fatalf("RestoreStores of a partial snapshot: %v", err)
	}
	if good.Peek() != "ok" {
		t.Errorf("good store after the restore: %q", good.Peek())
	}
}

// A value of another type and an undeclared name are errors of their own: the rest is applied.
func TestStoreRestoreBroken(t *testing.T) {
	a := declare(t, "test.store.a", 1)
	b := declare(t, "test.store.b", "x")
	keep := declare(t, "test.store.keep", "stay")

	data := []byte(`{"test.store.a":"one","test.store.b":"two","test.store.gone":1}`)
	err := RestoreStores(data)
	if err == nil {
		t.Fatal("RestoreStores accepted a wrong type and an undeclared store")
	}
	for _, want := range []string{`"test.store.a"`, `"test.store.gone"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	if a.Peek() != 1 {
		t.Errorf("a store of a wrong type changed: %d", a.Peek())
	}
	if b.Peek() != "two" {
		t.Errorf("the valid store was not restored: %q", b.Peek())
	}
	if keep.Peek() != "stay" {
		t.Errorf("a store absent from the snapshot changed: %q", keep.Peek())
	}

	if err := RestoreStores([]byte("{")); err == nil {
		t.Error("RestoreStores accepted malformed JSON")
	}
	if err := RestoreStores([]byte("null")); err == nil {
		t.Error("RestoreStores accepted null")
	}
}

// An older snapshot need not name every store the app declares now: a store it leaves out keeps the
// value NewStore gave it and the document is no error, while the stores it names are set.
func TestStoreRestoreMissing(t *testing.T) {
	theme := declare(t, "test.store.theme", "light")
	zoom := declare(t, "test.store.zoom", 3)

	if err := RestoreStores([]byte(`{"test.store.zoom":7}`)); err != nil {
		t.Fatalf("RestoreStores of a snapshot that leaves a store out: %v", err)
	}
	if theme.Peek() != "light" {
		t.Errorf("a store the snapshot does not name: %q, want the declared light", theme.Peek())
	}
	if zoom.Peek() != 7 {
		t.Errorf("zoom after the restore: %d, want 7", zoom.Peek())
	}
}

func TestStoreDeclare(t *testing.T) {
	t.Run("duplicate name", func(t *testing.T) {
		declare(t, "test.store.dup", 1)
		defer func() {
			if recover() == nil {
				t.Error("a second store with the same name did not panic")
			}
		}()
		NewStore("test.store.dup", 2)
	})
	t.Run("empty name", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("a store without a name did not panic")
			}
		}()
		NewStore("", 1)
	})
}

type scoresCodec struct{}

// Encode writes a map with int keys as parallel slices, which JSON carries.
func (scoresCodec) Encode(m map[int]string) ([]byte, error) {
	keys := slices.Sorted(maps.Keys(m))
	values := make([]string, len(keys))
	for i, k := range keys {
		values[i] = m[k]
	}
	return json.Marshal([2]any{keys, values})
}

func (scoresCodec) Decode(b []byte) (map[int]string, error) {
	var w [2]json.RawMessage
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	var keys []int
	var values []string
	if err := json.Unmarshal(w[0], &keys); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(w[1], &values); err != nil {
		return nil, err
	}
	if len(keys) != len(values) {
		return nil, errors.New("keys and values differ in length")
	}
	m := make(map[int]string, len(keys))
	for i, k := range keys {
		m[k] = values[i]
	}
	return m, nil
}

func TestStoreCodec(t *testing.T) {
	scores := NewStoreCodec("test.store.scores", map[int]string{1: "a", 2: "b"}, scoresCodec{})
	t.Cleanup(func() {
		storeMu.Lock()
		delete(stores, "test.store.scores")
		storeMu.Unlock()
	})
	data, err := SnapshotStores()
	if err != nil {
		t.Fatalf("SnapshotStores with a codec: %v", err)
	}
	scores.Set(map[int]string{1: "x", 3: "c"})
	if err := RestoreStores(data); err != nil {
		t.Fatalf("RestoreStores with a codec: %v", err)
	}
	want := map[int]string{1: "a", 2: "b"}
	if got := scores.Peek(); !maps.Equal(got, want) {
		t.Errorf("restored %v, want %v", got, want)
	}
	if err := RestoreStores([]byte(`{"test.store.scores":[["x"],[]]}`)); err == nil {
		t.Error("the codec error did not reach the caller")
	}
}
