package rx

import (
	"slices"
	"testing"
)

var _ Reader[[]int] = (*Slice[int])(nil)

func TestSliceMutations(t *testing.T) {
	reset(t)
	s := NewSlice([]int{1, 2, 3})

	s.Append(4)
	if got := s.Peek(); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatalf("after Append: %v", got)
	}
	s.Insert(1, 9)
	if got := s.Peek(); !slices.Equal(got, []int{1, 9, 2, 3, 4}) {
		t.Fatalf("after Insert: %v", got)
	}
	s.SetAt(0, 7)
	if got := s.Peek(); !slices.Equal(got, []int{7, 9, 2, 3, 4}) {
		t.Fatalf("after SetAt: %v", got)
	}
	s.Remove(1)
	if got := s.Peek(); !slices.Equal(got, []int{7, 2, 3, 4}) {
		t.Fatalf("after Remove: %v", got)
	}
	s.Set([]int{5})
	if got := s.Peek(); !slices.Equal(got, []int{5}) {
		t.Fatalf("after Set: %v", got)
	}
	if s.Len() != 1 || s.At(0) != 5 {
		t.Fatalf("Len=%d At(0)=%d", s.Len(), s.At(0))
	}
	s.Update(func(items []int) { items[0] = 6 })
	if got := s.Peek(); !slices.Equal(got, []int{6}) {
		t.Fatalf("after Update: %v", got)
	}
}

// Neither the array passed to NewSlice or Set nor the one Get returns aliases the stored one.
func TestSliceCopiesInAndOut(t *testing.T) {
	reset(t)
	items := []int{1, 2, 3}
	s := NewSlice(items)
	items[0] = 100
	if s.At(0) != 1 {
		t.Fatalf("NewSlice kept the caller's array: %v", s.Peek())
	}
	got := s.Get()
	got[1] = 100
	if s.At(1) != 2 {
		t.Fatalf("Get returned the stored array: %v", s.Peek())
	}
	s.Update(func(v []int) { v[0] = 50 })
	if s.At(0) != 50 {
		t.Fatalf("Update did not store its change: %v", s.Peek())
	}
}

func TestSliceNotifiesOncePerBatch(t *testing.T) {
	reset(t)
	s := NewSlice([]int{1})
	runs := 0
	var seen []int
	stop := Effect(func() {
		runs++
		seen = s.Get()
	})
	defer stop()
	if runs != 1 || !slices.Equal(seen, []int{1}) {
		t.Fatalf("first run: runs=%d seen=%v", runs, seen)
	}
	s.Append(2)
	s.Append(3)
	if runs != 1 {
		t.Fatalf("a mutation ran the effect: runs=%d", runs)
	}
	Flush()
	if runs != 2 || !slices.Equal(seen, []int{1, 2, 3}) {
		t.Fatalf("after Flush: runs=%d seen=%v", runs, seen)
	}
	Batch(func() {
		s.SetAt(0, 10)
		s.Remove(0)
		s.Update(func(v []int) { v[0] = 20 })
	})
	if runs != 3 || !slices.Equal(seen, []int{20, 3}) {
		t.Fatalf("after Batch: runs=%d seen=%v", runs, seen)
	}
}

// A mutation made before anyone observes still leaves the value for the first reader.
func TestSliceSetUnobserved(t *testing.T) {
	reset(t)
	s := NewSlice([]int(nil))
	s.Append(1)
	if got := s.Get(); !slices.Equal(got, []int{1}) {
		t.Fatalf("Get unobserved: %v", got)
	}
}
