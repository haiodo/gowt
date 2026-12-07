package gowt

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/haiodo/gowt/rx"
)

// Store is a named rx.State[T] that a snapshot carries: the state of an app that outlives a screen,
// a test or a restart. It embeds the state, so Get, Peek, Set, Update and Post are the state's, and
// Bind(s.State) or Watch(w, s, apply) bind it as a plain state. NewStore declares it in the package
// registry that SnapshotStores reads; nothing is collected from the widgets.
type Store[T any] struct {
	*rx.State[T]
	name   string
	encode func(T) ([]byte, error)
	decode func([]byte) (T, error)
}

// StoreCodec is how a Store's value travels in a snapshot: Encode returns its JSON, Decode reads it
// back. The default, used by NewStore, is encoding/json.
type StoreCodec[T any] interface {
	Encode(T) ([]byte, error)
	Decode([]byte) (T, error)
}

// NewStore declares a store named name with the initial value v, encoded as JSON. Values are
// compared as rx.New compares them, with ==; a value whose type cannot be compared, a slice or a
// map, notifies on every Set, as rx.NewFunc with a nil eq. The name is how a snapshot finds the
// store, so it must be unique in the process: a second NewStore with the same name panics, as one
// with an empty name. Call it once, at startup.
func NewStore[T any](name string, v T) *Store[T] {
	return newStore(name, v, jsonCodec[T]{})
}

// NewStoreCodec is NewStore with a codec for a value encoding/json does not carry, such as a map
// with non-string keys.
func NewStoreCodec[T any](name string, v T, codec StoreCodec[T]) *Store[T] {
	if codec == nil {
		panic("gowt: NewStoreCodec: nil codec")
	}
	return newStore(name, v, codec)
}

// Name returns the name the store was declared with.
func (s *Store[T]) Name() string { return s.name }

// storeEq is the equality of a Store: == as rx.New for values whose type can be compared, never
// equal for the rest, so every Set notifies. The check is on the runtime type, since a value of an
// interface type or of a struct holding one may carry a slice.
func storeEq[T any](a, b T) bool {
	ta := reflect.TypeOf(a)
	if ta == nil {
		return reflect.TypeOf(b) == nil
	}
	return ta == reflect.TypeOf(b) && ta.Comparable() && any(a) == any(b)
}

// jsonCodec is the default StoreCodec.
type jsonCodec[T any] struct{}

func (jsonCodec[T]) Encode(v T) ([]byte, error) { return json.Marshal(v) }

func (jsonCodec[T]) Decode(b []byte) (T, error) {
	var v T
	err := json.Unmarshal(b, &v)
	return v, err
}

// storeEntry is a declared store as the snapshot sees it: no type parameter, so one registry holds
// the stores of every type.
type storeEntry struct {
	encode func() ([]byte, error)
	decode func([]byte) error
}

var (
	storeMu sync.Mutex
	stores  = map[string]storeEntry{}
)

func newStore[T any](name string, v T, codec StoreCodec[T]) *Store[T] {
	if name == "" {
		panic("gowt: NewStore: a store needs a name")
	}
	s := &Store[T]{State: rx.NewFunc(v, storeEq[T]), name: name, encode: codec.Encode, decode: codec.Decode}
	e := storeEntry{
		encode: func() ([]byte, error) { return s.encode(s.State.Peek()) },
		decode: func(b []byte) error {
			v, err := s.decode(b)
			if err != nil {
				return err
			}
			s.State.Set(v)
			return nil
		},
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	if _, ok := stores[name]; ok {
		panic(fmt.Errorf("gowt: NewStore(%q): a store with that name is already declared", name))
	}
	stores[name] = e
	return s
}

// SnapshotStores returns every declared store as one JSON object, name to value, for the QA build
// and the development mode to keep; the plain build writes nothing to disk. A store whose value
// does not encode is left out and its error returned, with the errors of the others, so one bad
// store does not stop the rest. Call it on the UI thread while the event loop runs (App.Sync): it
// reads the values; before Run it works from any goroutine.
func SnapshotStores() ([]byte, error) {
	storeMu.Lock()
	names := make([]string, 0, len(stores))
	entries := make(map[string]storeEntry, len(stores))
	for name, e := range stores {
		names = append(names, name)
		entries[name] = e
	}
	storeMu.Unlock()
	slices.Sort(names)
	values := make(map[string]json.RawMessage, len(names))
	var errs []error
	for _, name := range names {
		b, err := entries[name].encode()
		if err == nil && !json.Valid(b) {
			err = errors.New("the codec did not return JSON")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("gowt: store %q: %w", name, err))
			continue
		}
		values[name] = b
	}
	data, err := json.Marshal(values)
	if err != nil {
		errs = append(errs, fmt.Errorf("gowt: snapshot: %w", err))
	}
	return data, errors.Join(errs...)
}

// RestoreStores applies the values of a snapshot to the stores it names, in one batch. A store
// absent from the snapshot keeps its value; an undeclared name, a value of another type or one the
// codec refuses are returned, with the errors of the others, while the rest are still set. Call it
// on the UI thread while the event loop runs (App.Sync): the values go through Set; before Run it
// works from any goroutine.
func RestoreStores(data []byte) error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return fmt.Errorf("gowt: snapshot: %w", err)
	}
	if values == nil {
		return errors.New("gowt: snapshot: not a JSON object")
	}
	storeMu.Lock()
	entries := make(map[string]storeEntry, len(stores))
	for name, e := range stores {
		entries[name] = e
	}
	storeMu.Unlock()
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	var errs []error
	rx.Batch(func() {
		for _, name := range names {
			e, ok := entries[name]
			if !ok {
				errs = append(errs, fmt.Errorf("gowt: snapshot names an undeclared store %q", name))
				continue
			}
			if err := e.decode(values[name]); err != nil {
				errs = append(errs, fmt.Errorf("gowt: store %q: %w", name, err))
			}
		}
	})
	return errors.Join(errs...)
}

// Snapshot returns the snapshot of the app as one JSON document: the declared stores under "stores",
// name to value, and the state of every widget Remember named under "remembered", key to state.
// Nothing else is collected from the widgets, so the app decides what the snapshot holds.
//
//	{"remembered":{"notes.window":{"x":80,"y":40,"width":900,"height":600,"focus":"editor"}},
//	 "stores":{"theme":"dark"}}
//
// Like SnapshotStores it leaves out what does not encode and returns the errors of the rest, with
// the good part of the document. Call it on the UI thread while the event loop runs (App.Sync): it
// reads the windows; before Run only the stores are there.
func Snapshot() ([]byte, error) {
	stores, err := SnapshotStores()
	values, rerr := snapshotRemembered()
	doc := struct {
		Stores     json.RawMessage            `json:"stores"`
		Remembered map[string]json.RawMessage `json:"remembered"`
	}{Stores: stores, Remembered: values}
	data, merr := json.Marshal(doc)
	if merr != nil {
		merr = fmt.Errorf("gowt: snapshot: %w", merr)
	}
	return data, errors.Join(err, rerr, merr)
}

// Restore applies a snapshot of Snapshot to the stores and the remembered widgets it names, all in
// one batch. A widget or a store absent from the snapshot keeps its state; an undeclared key, a
// value of another type or one the widget refuses are returned, with the errors of the others, while
// the rest are still applied. Nothing is dropped from the app: a key the interface does not declare,
// a closed window or a control with another ID is an error the caller logs, and the app runs on.
// Call it on the UI thread after the interface is built (App.Sync); before Run it restores the stores.
func Restore(data []byte) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("gowt: snapshot: %w", err)
	}
	if doc == nil {
		return errors.New("gowt: snapshot: not a JSON object")
	}
	var errs []error
	for name := range doc {
		if name != "stores" && name != "remembered" {
			errs = append(errs, fmt.Errorf("gowt: snapshot has an unknown section %q", name))
		}
	}
	rx.Batch(func() {
		if stores, ok := doc["stores"]; ok {
			if err := RestoreStores(stores); err != nil {
				errs = append(errs, err)
			}
		}
		if values, ok := doc["remembered"]; ok {
			errs = append(errs, restoreRemembered(values)...)
		}
	})
	return errors.Join(errs...)
}
