package rx

import "slices"

// Slice is state holding a list: a thin State[[]T] that replaces the array on every mutation. The
// stored array never escapes, so each change goes through one Set and the observers hear it.
type Slice[T any] struct {
	s *State[[]T]
}

// NewSlice makes a Slice holding a copy of items.
func NewSlice[T any](items []T) *Slice[T] {
	return &Slice[T]{s: NewFunc(slices.Clone(items), nil)}
}

// Get returns a copy of the items and subscribes the running Derived or Effect.
func (s *Slice[T]) Get() []T { return slices.Clone(s.s.Get()) }

// Peek returns a copy of the items without subscribing.
func (s *Slice[T]) Peek() []T { return slices.Clone(s.s.Peek()) }

// Len counts the items and subscribes like Get.
func (s *Slice[T]) Len() int { return len(s.s.Get()) }

// At returns item i and subscribes like Get; it panics when i is out of range, as a slice does.
func (s *Slice[T]) At(i int) T { return s.s.Get()[i] }

// Set replaces the items and notifies once.
func (s *Slice[T]) Set(items []T) { s.s.Set(slices.Clone(items)) }

// SetAt replaces item i and notifies once.
func (s *Slice[T]) SetAt(i int, v T) {
	next := s.Peek()
	next[i] = v
	s.s.Set(next)
}

// Append adds the items at the end and notifies once.
func (s *Slice[T]) Append(items ...T) { s.s.Set(append(s.Peek(), items...)) }

// Insert puts v at index i, moving the rest, and notifies once.
func (s *Slice[T]) Insert(i int, v T) { s.s.Set(slices.Insert(s.Peek(), i, v)) }

// Remove deletes item i and notifies once.
func (s *Slice[T]) Remove(i int) { s.s.Set(slices.Delete(s.Peek(), i, i+1)) }

// Update lets f rewrite a copy of the items and notifies once, however many changes f makes.
func (s *Slice[T]) Update(f func(items []T)) {
	next := s.Peek()
	f(next)
	s.s.Set(next)
}
