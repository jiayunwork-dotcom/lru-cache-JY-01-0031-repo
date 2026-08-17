package store

import (
	"os"
	"path/filepath"
	"testing"

	"lru-cache/internal/wal"
)

func TestOpenFreshPutGet(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	if err := s.Put("a", "1"); err != nil {
		t.Fatal(err)
	}
	v, ok := s.Get("a")
	if !ok || v != "1" {
		t.Errorf("Get(a) = %q %v, want 1 true", v, ok)
	}
}

func TestCheckpointAndRecovery(t *testing.T) {
	dir := t.TempDir()

	// session 1: put data, checkpoint
	s, _ := Open(dir, 3)
	s.Put("x", "10")
	s.Put("y", "20")
	s.Put("z", "30")
	if err := s.Checkpoint(); err != nil {
		t.Fatalf("Checkpoint: %v", err)
	}
	s.Close()

	// session 2: reopen, verify state
	s2, _ := Open(dir, 3)
	defer s2.Close()

	v, ok := s2.Get("x")
	if !ok || v != "10" {
		t.Errorf("after recovery Get(x) = %q %v, want 10 true", v, ok)
	}
	v, ok = s2.Get("y")
	if !ok || v != "20" {
		t.Errorf("after recovery Get(y) = %q %v, want 20 true", v, ok)
	}
	v, ok = s2.Get("z")
	if !ok || v != "30" {
		t.Errorf("after recovery Get(z) = %q %v, want 30 true", v, ok)
	}
}

func TestWALReplayAfterCrash(t *testing.T) {
	dir := t.TempDir()

	// session 1: checkpoint, then add more without checkpoint (simulates crash)
	s, _ := Open(dir, 5)
	s.Put("a", "1")
	s.Checkpoint()
	s.Put("b", "2")
	s.Put("c", "3")
	s.Close() // no checkpoint for b,c — they are in WAL only

	// session 2: WAL should replay b and c
	s2, _ := Open(dir, 5)
	defer s2.Close()

	if s2.WalRecovered != 2 {
		t.Errorf("WalRecovered = %d, want 2", s2.WalRecovered)
	}
	for _, k := range []string{"a", "b", "c"} {
		if _, ok := s2.Get(k); !ok {
			t.Errorf("key %q missing after WAL replay", k)
		}
	}
}

func TestWALTruncatedMidWrite(t *testing.T) {
	dir := t.TempDir()

	// session 1: write snapshot + some WAL
	s, _ := Open(dir, 5)
	s.Put("base", "ok")
	s.Checkpoint()
	s.Put("committed", "yes")
	s.Put("will-be-lost", "partial")
	s.Close()

	// corrupt WAL: chop last 5 bytes to simulate crash mid-write
	walPath := filepath.Join(dir, walFile)
	data, _ := os.ReadFile(walPath)
	os.WriteFile(walPath, data[:len(data)-5], 0644)

	// session 2: should recover "base" from snap + "committed" from WAL
	s2, _ := Open(dir, 5)
	defer s2.Close()

	if !s2.WasTruncated {
		t.Error("expected WasTruncated=true")
	}
	if _, ok := s2.Get("base"); !ok {
		t.Error("base should be present from snapshot")
	}
	if _, ok := s2.Get("committed"); !ok {
		t.Error("committed should be recovered from WAL")
	}
	if _, ok := s2.Get("will-be-lost"); ok {
		t.Error("will-be-lost should NOT be present (truncated)")
	}
}

func TestEvictionOrderPreservedAcrossRestart(t *testing.T) {
	dir := t.TempDir()

	s, _ := Open(dir, 3)
	s.Put("a", "1")
	s.Put("b", "2")
	s.Put("c", "3")
	// access a to make it MRU: order = a, c, b
	s.Get("a")
	s.Checkpoint()
	s.Close()

	// reopen and insert d — should evict b (LRU)
	s2, _ := Open(dir, 3)
	defer s2.Close()
	s2.Put("d", "4")

	if _, ok := s2.Get("b"); ok {
		t.Error("b should have been evicted (was LRU)")
	}
	if _, ok := s2.Get("a"); !ok {
		t.Error("a should still be present")
	}
	if _, ok := s2.Get("c"); !ok {
		t.Error("c should still be present")
	}
	if _, ok := s2.Get("d"); !ok {
		t.Error("d should be present")
	}
}

func TestDeletePersists(t *testing.T) {
	dir := t.TempDir()

	s, _ := Open(dir, 5)
	s.Put("del-me", "val")
	s.Delete("del-me")
	s.Checkpoint()
	s.Close()

	s2, _ := Open(dir, 5)
	defer s2.Close()
	if _, ok := s2.Get("del-me"); ok {
		t.Error("deleted key should not persist after checkpoint")
	}
}

func TestCheckpointTruncatesWAL(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)
	s.Put("a", "1")
	s.Put("b", "2")

	walPath := filepath.Join(dir, walFile)
	info, _ := os.Stat(walPath)
	if info.Size() == 0 {
		t.Fatal("WAL should have data before checkpoint")
	}

	s.Checkpoint()

	info, _ = os.Stat(walPath)
	if info.Size() != 0 {
		t.Errorf("WAL size after checkpoint = %d, want 0", info.Size())
	}
	s.Close()
}

func TestStoreCapacityFromSnapshot(t *testing.T) {
	dir := t.TempDir()

	s, _ := Open(dir, 7)
	s.Put("x", "1")
	s.Checkpoint()
	s.Close()

	// reopen with different cap param — snapshot cap (7) wins
	s2, _ := Open(dir, 100)
	defer s2.Close()
	if s2.Cap() != 7 {
		t.Errorf("Cap = %d, want 7 (from snapshot)", s2.Cap())
	}
}

func TestStoreStats(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)
	defer s.Close()

	s.Put("k", "v")
	s.Get("k")       // hit
	s.Get("missing") // miss

	hits, misses, _ := s.Stats()
	if hits != 1 {
		t.Errorf("hits = %d, want 1", hits)
	}
	if misses != 1 {
		t.Errorf("misses = %d, want 1", misses)
	}
}

func TestStoreKeysOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)
	defer s.Close()

	s.Put("a", "1")
	s.Put("b", "2")
	s.Put("c", "3")
	s.Get("a") // a becomes MRU

	keys := s.Keys()
	want := []string{"a", "c", "b"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Errorf("keys[%d] = %q, want %q", i, keys[i], want[i])
		}
	}
}

func TestMultipleCheckpoints(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)

	s.Put("a", "1")
	s.Checkpoint()
	s.Put("b", "2")
	s.Checkpoint()
	s.Put("c", "3")
	s.Checkpoint()
	s.Close()

	s2, _ := Open(dir, 5)
	defer s2.Close()

	for _, k := range []string{"a", "b", "c"} {
		if _, ok := s2.Get(k); !ok {
			t.Errorf("key %q missing after multiple checkpoints", k)
		}
	}
	if s2.WalRecovered != 0 {
		t.Errorf("WalRecovered = %d, want 0 (all checkpointed)", s2.WalRecovered)
	}
}

func TestWALDeleteReplay(t *testing.T) {
	dir := t.TempDir()

	s, _ := Open(dir, 5)
	s.Put("a", "1")
	s.Put("b", "2")
	s.Checkpoint()
	s.Delete("a") // in WAL only
	s.Close()

	s2, _ := Open(dir, 5)
	defer s2.Close()

	if _, ok := s2.Get("a"); ok {
		t.Error("a should be deleted after WAL replay")
	}
	if _, ok := s2.Get("b"); !ok {
		t.Error("b should still exist")
	}
}

func TestOpenClosedStoreOperations(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)
	s.Close()

	if err := s.Put("k", "v"); err == nil {
		t.Error("Put on closed store should error")
	}
	if err := s.Delete("k"); err == nil {
		t.Error("Delete on closed store should error")
	}
	if _, ok := s.Get("k"); ok {
		t.Error("Get on closed store should return false")
	}
	if s.Len() != 0 {
		t.Error("Len on closed store should be 0")
	}
}

func TestCorruptSnapshotFallsBackToFresh(t *testing.T) {
	dir := t.TempDir()
	snapPath := filepath.Join(dir, snapshotFile)

	// write garbage snapshot
	os.WriteFile(snapPath, []byte("not a valid snapshot"), 0644)

	// also write some WAL
	w, _ := wal.Open(filepath.Join(dir, walFile))
	w.Append(wal.Record{Op: wal.OpPut, Key: "from-wal", Value: "ok"})
	w.Close()

	s, err := Open(dir, 5)
	if err != nil {
		t.Fatalf("Open with corrupt snapshot: %v", err)
	}
	defer s.Close()

	// WAL should still replay onto fresh cache
	if _, ok := s.Get("from-wal"); !ok {
		t.Error("from-wal should be present from WAL replay")
	}
}

func TestHitRateAfterRecovery(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 5)
	s.Put("a", "1")
	s.Checkpoint()
	s.Close()

	s2, _ := Open(dir, 5)
	defer s2.Close()

	// stats should be fresh after recovery
	if s2.HitRate() != 0 {
		t.Errorf("HitRate after recovery = %f, want 0", s2.HitRate())
	}
	s2.Get("a") // hit
	s2.Get("b") // miss
	if s2.HitRate() != 0.5 {
		t.Errorf("HitRate = %f, want 0.5", s2.HitRate())
	}
}
