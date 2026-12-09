package jrt

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"
)

// hasher is what Java's HashMap uses for key identity: translated classes carry
// HashCode/Equals (cocoa's id compares by native handle, not by Go pointer).
type hasher interface {
	HashCode() int32
	Equals(other any) bool
}

type mapEntry struct {
	key, value any
}

// Map stands in for java.util.Map/HashMap: hashCode buckets with an equals scan, or plain Go
// equality for keys without HashCode/Equals.
type Map struct {
	buckets map[any][]mapEntry
}

// NewMap is new HashMap(capacity): the Java capacity is a sizing hint that Go's map has no use for.
func NewMap(args ...any) *Map { return &Map{buckets: map[any][]mapEntry{}} }

func bucketKey(k any) any {
	if h, ok := k.(hasher); ok {
		return h.HashCode()
	}
	if v := reflect.ValueOf(k); v.Kind() == reflect.Func {
		return v.Pointer() // ponytail: code pointer, so closures of one literal collide; Go funcs are not hashable
	}
	return k
}

func keysEqual(a, b any) bool {
	if h, ok := a.(hasher); ok {
		return h.Equals(b)
	}
	if va := reflect.ValueOf(a); va.Kind() == reflect.Func {
		vb := reflect.ValueOf(b)
		return vb.Kind() == reflect.Func && va.Pointer() == vb.Pointer()
	}
	return a == b
}

func (m *Map) find(k any) (any, int) {
	bk := bucketKey(k)
	for i, e := range m.buckets[bk] {
		if keysEqual(e.key, k) {
			return bk, i
		}
	}
	return bk, -1
}

func (m *Map) Get(k any) any {
	bk, i := m.find(k)
	if i < 0 {
		return nil
	}
	return m.buckets[bk][i].value
}

func (m *Map) ContainsKey(k any) bool {
	_, i := m.find(k)
	return i >= 0
}

func (m *Map) Put(k, v any) any {
	bk, i := m.find(k)
	if i < 0 {
		m.buckets[bk] = append(m.buckets[bk], mapEntry{k, v})
		return nil
	}
	old := m.buckets[bk][i].value
	m.buckets[bk][i].value = v
	return old
}

func (m *Map) Remove(k any) any {
	bk, i := m.find(k)
	if i < 0 {
		return nil
	}
	old := m.buckets[bk][i].value
	m.buckets[bk] = append(m.buckets[bk][:i], m.buckets[bk][i+1:]...)
	if len(m.buckets[bk]) == 0 {
		delete(m.buckets, bk)
	}
	return old
}

func (m *Map) Size() int32 {
	n := 0
	for _, b := range m.buckets {
		n += len(b)
	}
	return int32(n)
}

func (m *Map) IsEmpty() bool { return len(m.buckets) == 0 }

func (m *Map) Clear() { m.buckets = map[any][]mapEntry{} }

// List stands in for java.util.List/ArrayList and ConcurrentLinkedQueue. The mutex covers the
// queue use (Synchronizer.asyncExec may be called off the UI goroutine).
type List struct {
	mu    sync.Mutex
	items []any
	owner *Map // set on Map.EntrySet(): removals reach the map
}

// NewList is new ArrayList<>(), new ArrayList<>(initialCapacity) or new ArrayList<>(collection).
func NewList(arg ...any) *List {
	if len(arg) == 1 {
		if src, ok := arg[0].(*List); ok {
			return &List{items: src.ToArray()}
		}
	}
	return &List{}
}

// Add covers add(E) and add(int index, E).
func (l *List) Add(a ...any) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(a) == 2 {
		i := int(a[0].(int32))
		l.items = append(l.items[:i], append([]any{a[1]}, l.items[i:]...)...)
		return true
	}
	l.items = append(l.items, a[0])
	return true
}

func (l *List) Get(i int32) any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.items[i]
}

func (l *List) Peek() any {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.items) == 0 {
		return nil
	}
	return l.items[0]
}

func (l *List) Poll() any {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.items) == 0 {
		return nil
	}
	v := l.items[0]
	l.items[0] = nil
	l.items = l.items[1:]
	return v
}

func (l *List) Size() int32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return int32(len(l.items))
}

func (l *List) IsEmpty() bool { return l.Size() == 0 }

func (l *List) Clear() {
	l.mu.Lock()
	l.items = nil
	l.mu.Unlock()
}

func (l *List) AddAll(other *List) bool {
	for _, v := range other.items {
		l.Add(v)
	}
	return true
}

// Remove is java.util.List.remove(Object): drops the first equal element.
func (l *List) Remove(v any) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, e := range l.items {
		if keysEqual(e, v) {
			// slices.Delete zeroes the vacated slot: append would leave the removed element reachable from the backing array.
			l.items = slices.Delete(l.items, i, i+1)
			return true
		}
	}
	return false
}

// RemoveIf takes Java's Predicate as a func(any) bool; typed any because a translated
// method-reference argument has no Go type of its own yet.
func (l *List) RemoveIf(predicate any) bool {
	pred := func(v any) bool {
		if p, ok := predicate.(func(any) bool); ok {
			return p(v)
		}
		return callFunc(predicate, v).(bool) // a typed func(*Elem) bool
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.items[:0]
	for _, v := range l.items {
		if !pred(v) {
			kept = append(kept, v)
		} else if e, ok := v.(*MapEntry); ok && l.owner != nil {
			l.owner.Remove(e.key) // an entry set is a live view of its map
		}
	}
	removed := len(kept) != len(l.items)
	l.items = kept
	return removed
}

// ListOf is List.of(e1, e2, ...).
// A lone array of references ([]any, []*Control, []string...) is the varargs array of Stream.of(T...) /
// Arrays.asList(T...), spread as Java does; a lone primitive array (int[]) stays one element, as in Java.
func ListOf(elems ...any) *List {
	if len(elems) == 1 {
		if a, ok := elems[0].([]any); ok {
			elems = a
		} else if v := reflect.ValueOf(elems[0]); v.Kind() == reflect.Slice && !isPrimitiveKind(v.Type().Elem().Kind()) {
			elems = make([]any, v.Len())
			for i := range elems {
				elems[i] = v.Index(i).Interface()
			}
		}
	}
	return &List{items: elems}
}

func isPrimitiveKind(k reflect.Kind) bool {
	return k >= reflect.Bool && k <= reflect.Complex128
}

// Contains is List.contains(Object).
func (l *List) Contains(v any) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.items {
		if keysEqual(e, v) {
			return true
		}
	}
	return false
}

// ForEach is Iterable.forEach(Consumer): the action is a Go func of the element type (or an
// untyped marker), called through reflect because the list itself is erased to any.
func (l *List) ForEach(action any) {
	l.mu.Lock()
	items := append([]any(nil), l.items...)
	l.mu.Unlock()
	for _, v := range items {
		callErased(action, v)
	}
}

// ForEachOrdered is Stream.forEachOrdered: streams here are lists, already in order.
func (l *List) ForEachOrdered(action any) { l.ForEach(action) }

// ForEach is Map.forEach(BiConsumer), same erased call as List.ForEach.
func (m *Map) ForEach(action any) {
	for _, b := range m.buckets {
		for _, e := range b {
			callErased(action, e.key, e.value)
		}
	}
}

// MapEntry is Map.Entry.
type MapEntry struct{ key, value any }

func (e *MapEntry) GetKey() any   { return e.key }
func (e *MapEntry) GetValue() any { return e.value }

// EntrySet lists the entries by ascending int32 key: a HashMap of small Integer keys iterates in
// that order. Ceiling: other key types come out in an unspecified order.
func (m *Map) EntrySet() *List {
	var entries []any
	for _, b := range m.buckets {
		for _, e := range b {
			entries = append(entries, &MapEntry{e.key, e.value})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		a, aok := entries[i].(*MapEntry).key.(int32)
		b, bok := entries[j].(*MapEntry).key.(int32)
		return aok && bok && a < b
	})
	l := ListOf(entries...)
	l.owner = m
	return l
}

func callErased(fn any, args ...any) {
	f := reflect.ValueOf(fn)
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.Zero(f.Type().In(i))
		if a != nil {
			in[i] = reflect.ValueOf(a)
		}
	}
	f.Call(in)
}

// ToArray is List.toArray(): a snapshot, also what a for-each over the list ranges over.
func (l *List) ToArray() []any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]any(nil), l.items...)
}

func (l *List) String() string { return fmt.Sprint(l.ToArray()) }

// Equals is List.equals: the same elements in the same order.
func (l *List) Equals(o any) bool {
	other, ok := o.(*List)
	if !ok || other == nil {
		return false
	}
	if other == l {
		return true
	}
	return reflect.DeepEqual(l.ToArray(), other.ToArray())
}

// ArraysAsList is Arrays.asList(array) for any slice type.
func ArraysAsList(array any) *List {
	v := reflect.ValueOf(array)
	l := &List{items: make([]any, v.Len())}
	for i := range l.items {
		l.items[i] = v.Index(i).Interface()
	}
	return l
}

// ToSlice is list.toArray(new T[0]): the snapshot as a typed slice (nil elements stay zero).
func ToSlice[T any](l *List) []T {
	items := l.ToArray()
	out := make([]T, len(items))
	for i, v := range items {
		if v != nil {
			out[i] = v.(T)
		}
	}
	return out
}

// CurrentTimeMillis is System.currentTimeMillis().
func CurrentTimeMillis() int64 { return time.Now().UnixMilli() }

// CopyOf is Arrays.copyOf: truncated or zero-padded to n.
func CopyOf[T any](a []T, n int32) []T {
	out := make([]T, n)
	copy(out, a)
	return out
}

// Fill is Arrays.fill(a, v).
func Fill[T any](a []T, v T) {
	for i := range a {
		a[i] = v
	}
}
