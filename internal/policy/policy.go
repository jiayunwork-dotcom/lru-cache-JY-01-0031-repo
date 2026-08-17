// Package policy records cache-access statistics (hits, misses, evictions).
//
// It is intentionally decoupled from the cache implementation so that a caller
// can attach a *Stats to a cache and read aggregated counters after a run.
package policy

// Stats accumulates cache access counters.
type Stats struct {
	Hits       int
	Misses     int
	Evictions  int
}

// RecordHit increments the hit counter.
func (s *Stats) RecordHit() {
	if s == nil {
		return
	}
	s.Hits++
}

// RecordMiss increments the miss counter.
func (s *Stats) RecordMiss() {
	if s == nil {
		return
	}
	s.Misses++
}

// RecordEvict increments the eviction counter.
func (s *Stats) RecordEvict() {
	if s == nil {
		return
	}
	s.Evictions++
}

// HitRate returns the fraction of accesses that were hits, in [0, 1].
// It returns 0 when no access has been recorded.
func (s *Stats) HitRate() float64 {
	if s == nil {
		return 0
	}
	total := s.Hits + s.Misses
	if total == 0 {
		return 0
	}
	return float64(s.Hits) / float64(total)
}
