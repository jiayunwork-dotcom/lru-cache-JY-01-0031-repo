package cache

import (
	"errors"
	"testing"
)

func TestCacheNewInvalidCap(t *testing.T) {
	if _, err := New(0); !errors.Is(err, ErrInvalidCap) {
		t.Errorf("New(0) err = %v, want ErrInvalidCap", err)
	}
	if _, err := New(-1); !errors.Is(err, ErrInvalidCap) {
		t.Errorf("New(-1) err = %v, want ErrInvalidCap", err)
	}
	c, err := New(2)
	if err != nil {
		t.Fatalf("New(2) unexpected err: %v", err)
	}
	if c.Cap != 2 {
		t.Errorf("Cap = %d, want 2", c.Cap)
	}
}

func TestCachePutGet(t *testing.T) {
	c, _ := New(2)
	if v, ok := c.Get("a"); ok || v != "" {
		t.Errorf("Get on empty: v=%q ok=%v, want \"\" false", v, ok)
	}
	c.Put("a", "1")
	v, ok := c.Get("a")
	if !ok || v != "1" {
		t.Errorf("Get(a) = %q %v, want 1 true", v, ok)
	}
	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
	if c.Stats.Hits != 1 || c.Stats.Misses != 1 {
		t.Errorf("stats = %+v, want hits=1 misses=1", c.Stats)
	}
}

func TestCacheEvictionOrder(t *testing.T) {
	c, _ := New(3)
	c.Put("a", "1")
	c.Put("b", "2")
	c.Put("c", "3")
	// a is least-recently-used; inserting d evicts a.
	c.Put("d", "4")
	if c.Len() != 3 {
		t.Fatalf("Len = %d, want 3", c.Len())
	}
	if _, ok := c.Get("a"); ok {
		t.Error("a should have been evicted")
	}
	if _, ok := c.Get("d"); !ok {
		t.Error("d should be present")
	}
	want := []string{"d", "c", "b"}
	got := c.Keys()
	if len(got) != len(want) {
		t.Fatalf("Keys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Keys[%d] = %q, want %q (full %v)", i, got[i], want[i], got)
		}
	}
	if c.Stats.Evictions != 1 {
		t.Errorf("Evictions = %d, want 1", c.Stats.Evictions)
	}
}

func TestCacheUpdateExistingMovesToFront(t *testing.T) {
	c, _ := New(2)
	c.Put("a", "1")
	c.Put("b", "2") // [b, a]
	c.Put("a", "9") // update a -> [a, b]
	if v, _ := c.Get("a"); v != "9" {
		t.Errorf("Get(a) = %q, want 9", v)
	}
	want := []string{"a", "b"}
	got := c.Keys()
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Keys = %v, want %v", got, want)
	}
}

func TestCacheDelete(t *testing.T) {
	c, _ := New(2)
	c.Put("a", "1")
	c.Put("b", "2")
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Error("a should be deleted")
	}
	if v, ok := c.Get("b"); !ok || v != "2" {
		t.Errorf("Get(b) = %q %v, want 2 true", v, ok)
	}
	c.Delete("missing") // no-op, must not panic
	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1", c.Len())
	}
}

func TestCacheKeysOrderOnAccess(t *testing.T) {
	c, _ := New(3)
	for _, k := range []string{"x", "y", "z"} {
		c.Put(k, k)
	}
	c.Get("x") // touch x -> [x, z, y]
	want := []string{"x", "z", "y"}
	got := c.Keys()
	if len(got) != len(want) {
		t.Fatalf("Keys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Keys[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
