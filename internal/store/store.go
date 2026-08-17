// Package store provides a persistent LRU cache backed by snapshot + WAL.
//
// The Store wraps an in-memory LRU cache and durably records every mutation to
// a write-ahead log. Periodically (or on demand), it creates a snapshot of the
// full cache state and truncates the WAL. On recovery, the store loads the last
// snapshot and replays any WAL entries written after that snapshot.
//
// Crash semantics: if the process crashes mid-WAL-write, the next Open will
// replay only complete, CRC-valid records (committed prefix). The cache state
// after recovery equals the last checkpoint plus all fully-committed WAL ops.
package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"lru-cache/internal/cache"
	"lru-cache/internal/snapshot"
	"lru-cache/internal/wal"
)

const (
	snapshotFile = "cache.snap"
	walFile      = "cache.wal"
)

var (
	// ErrNotOpen is returned when operations are performed on a closed store.
	ErrNotOpen = errors.New("store: not open")
)

// Store is a persistent LRU cache.
type Store struct {
	mu       sync.RWMutex
	cache    *cache.LRUCache
	wal      *wal.Log
	dir      string
	snapPath string
	walPath  string
	closed   bool

	// WalRecovered reports how many WAL records were replayed on Open.
	WalRecovered int
	// WasTruncated reports whether the WAL had trailing corrupt data on Open.
	WasTruncated bool
}

// Open opens or creates a persistent LRU cache in dir with the given capacity.
// If a snapshot exists, it is loaded first; then any WAL entries are replayed.
func Open(dir string, cap int) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("store: mkdir: %w", err)
	}

	snapPath := filepath.Join(dir, snapshotFile)
	walPath := filepath.Join(dir, walFile)

	// load snapshot if present
	c, err := loadOrCreateCache(snapPath, cap)
	if err != nil {
		return nil, err
	}

	// replay WAL
	records, wasTruncated, err := wal.ReplayWithTruncationInfo(walPath)
	if err != nil {
		return nil, fmt.Errorf("store: replay: %w", err)
	}
	for _, rec := range records {
		applyRecord(c, rec)
	}

	// open WAL for future appends (truncate corrupt tail if any)
	w, err := openWalFresh(walPath, records)
	if err != nil {
		return nil, err
	}

	return &Store{
		cache:        c,
		wal:          w,
		dir:          dir,
		snapPath:     snapPath,
		walPath:      walPath,
		WalRecovered: len(records),
		WasTruncated: wasTruncated,
	}, nil
}

// Get retrieves a value from the cache.
func (s *Store) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return "", false
	}
	return s.cache.Get(key)
}

// Put inserts or updates a key in the cache, logging to WAL before returning.
func (s *Store) Put(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrNotOpen
	}
	if err := s.wal.Append(wal.Record{Op: wal.OpPut, Key: key, Value: value}); err != nil {
		return fmt.Errorf("store: wal put: %w", err)
	}
	s.cache.Put(key, value)
	return nil
}

// Delete removes a key from the cache, logging to WAL.
func (s *Store) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrNotOpen
	}
	if err := s.wal.Append(wal.Record{Op: wal.OpDelete, Key: key}); err != nil {
		return fmt.Errorf("store: wal delete: %w", err)
	}
	s.cache.Delete(key)
	return nil
}

// Keys returns cache keys in MRU → LRU order.
func (s *Store) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil
	}
	return s.cache.Keys()
}

// Len returns the number of entries.
func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return 0
	}
	return s.cache.Len()
}

// Checkpoint writes a snapshot and truncates the WAL. This is the durable
// commit point: after a successful checkpoint, WAL data before this point is
// no longer needed.
func (s *Store) Checkpoint() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrNotOpen
	}

	snap := buildSnapshot(s.cache)
	if err := snapshot.Save(s.snapPath, snap); err != nil {
		return fmt.Errorf("store: checkpoint save: %w", err)
	}
	if err := s.wal.Truncate(); err != nil {
		return fmt.Errorf("store: checkpoint truncate: %w", err)
	}
	return nil
}

// Close flushes and closes the store. It does NOT auto-checkpoint.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.wal.Close()
}

// Cap returns the cache capacity.
func (s *Store) Cap() int {
	return s.cache.Cap
}

// HitRate returns the session hit rate.
func (s *Store) HitRate() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache.Stats.HitRate()
}

// Stats returns (hits, misses, evictions) for the current session.
func (s *Store) Stats() (hits, misses, evictions int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache.Stats.Hits, s.cache.Stats.Misses, s.cache.Stats.Evictions
}

func loadOrCreateCache(snapPath string, cap int) (*cache.LRUCache, error) {
	snap, err := snapshot.Load(snapPath)
	if err != nil {
		if isRecoverableSnapErr(err) {
			// no valid snapshot; start fresh
			c, cerr := cache.New(cap)
			if cerr != nil {
				return nil, fmt.Errorf("store: new cache: %w", cerr)
			}
			return c, nil
		}
		return nil, fmt.Errorf("store: load snapshot: %w", err)
	}

	// use the capacity from the snapshot if valid; otherwise fallback to requested
	useCap := snap.Cap
	if useCap <= 0 {
		useCap = cap
	}
	c, err := cache.New(useCap)
	if err != nil {
		return nil, fmt.Errorf("store: new cache from snap: %w", err)
	}

	// insert entries in reverse order (LRU→MRU) so final MRU order is correct
	for i := len(snap.Entries) - 1; i >= 0; i-- {
		c.Put(snap.Entries[i].Key, snap.Entries[i].Value)
	}
	// reset stats (snapshot load is not a user operation)
	c.Stats.Hits = 0
	c.Stats.Misses = 0
	c.Stats.Evictions = 0
	return c, nil
}

func applyRecord(c *cache.LRUCache, rec wal.Record) {
	switch rec.Op {
	case wal.OpPut:
		c.Put(rec.Key, rec.Value)
	case wal.OpDelete:
		c.Delete(rec.Key)
	}
}

func buildSnapshot(c *cache.LRUCache) *snapshot.Snapshot {
	keys := c.Keys()
	entries := make([]snapshot.Entry, len(keys))
	for i, k := range keys {
		v, _ := c.Get(k)
		entries[i] = snapshot.Entry{Key: k, Value: v}
	}
	// reset stats after snapshot build (Gets above are internal)
	c.Stats.Hits = 0
	c.Stats.Misses = 0
	return &snapshot.Snapshot{Cap: c.Cap, Entries: entries}
}

func isRecoverableSnapErr(err error) bool {
	if errors.Is(err, snapshot.ErrBadMagic) ||
		errors.Is(err, snapshot.ErrCorrupt) ||
		errors.Is(err, snapshot.ErrTruncated) ||
		errors.Is(err, snapshot.ErrUnsupportedVersion) {
		return true
	}
	// check for wrapped os.ErrNotExist (file not found)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return false
}

func openWalFresh(walPath string, validRecords []wal.Record) (*wal.Log, error) {
	// rewrite WAL with only valid records (discards corrupt tail)
	tmp := walPath + ".recover"
	w, err := wal.Open(tmp)
	if err != nil {
		return nil, fmt.Errorf("store: open recover wal: %w", err)
	}
	for _, r := range validRecords {
		if err := w.Append(r); err != nil {
			w.Close()
			os.Remove(tmp)
			return nil, fmt.Errorf("store: rewrite wal: %w", err)
		}
	}
	w.Close()

	// rename recovered WAL over original
	if err := os.Rename(tmp, walPath); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("store: rename wal: %w", err)
	}

	// open final WAL for append
	return wal.Open(walPath)
}
