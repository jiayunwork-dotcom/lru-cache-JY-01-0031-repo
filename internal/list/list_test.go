package list

import "testing"

func TestListPushFrontAndLen(t *testing.T) {
	l := New()
	if l.Len() != 0 {
		t.Fatalf("empty len = %d, want 0", l.Len())
	}
	l.PushFront("a")
	l.PushFront("b")
	if l.Len() != 2 {
		t.Fatalf("len = %d, want 2", l.Len())
	}
	if l.Front().Value != "b" || l.Back().Value != "a" {
		t.Errorf("front=%v back=%v, want b a", l.Front().Value, l.Back().Value)
	}
}

func TestListRemove(t *testing.T) {
	l := New()
	a := l.PushFront("a")
	b := l.PushFront("b")
	c := l.PushFront("c")
	l.Remove(b)
	if l.Len() != 2 {
		t.Fatalf("len = %d, want 2", l.Len())
	}
	if l.Front() != c || l.Back() != a {
		t.Errorf("after remove mid: front=%v back=%v", l.Front().Value, l.Back().Value)
	}
	// remove head and tail
	l.Remove(c)
	l.Remove(a)
	if l.Len() != 0 || l.Front() != nil || l.Back() != nil {
		t.Errorf("after removing all: len=%d front=%v back=%v", l.Len(), l.Front(), l.Back())
	}
}

func TestListRemoveNil(t *testing.T) {
	l := New()
	l.Remove(nil) // must not panic
	if l.Len() != 0 {
		t.Errorf("len = %d, want 0", l.Len())
	}
}

func TestListMoveToFront(t *testing.T) {
	l := New()
	a := l.PushFront("a")
	l.PushFront("b")
	l.PushFront("c")
	l.MoveToFront(a)
	if l.Front() != a {
		t.Errorf("front = %v, want a", l.Front().Value)
	}
	if l.Back().Value != "b" {
		t.Errorf("back = %v, want b", l.Back().Value)
	}
	if l.Len() != 3 {
		t.Errorf("len = %d, want 3", l.Len())
	}
}

func TestListBack(t *testing.T) {
	l := New()
	if l.Back() != nil {
		t.Errorf("empty Back = %v, want nil", l.Back())
	}
	l.PushFront("x")
	if l.Back().Value != "x" {
		t.Errorf("Back = %v, want x", l.Back().Value)
	}
}
