package policy

import (
	"math"
	"testing"
)

func TestPolicyRecord(t *testing.T) {
	var s Stats
	s.RecordHit()
	s.RecordHit()
	s.RecordMiss()
	s.RecordEvict()
	if s.Hits != 2 || s.Misses != 1 || s.Evictions != 1 {
		t.Errorf("counts = %+v, want hits=2 misses=1 evictions=1", s)
	}
}

func TestPolicyHitRate(t *testing.T) {
	var s Stats
	s.RecordHit()
	s.RecordHit()
	s.RecordMiss()
	got := s.HitRate()
	want := 2.0 / 3.0
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("HitRate = %v, want %v", got, want)
	}
}

func TestPolicyHitRateNoAccess(t *testing.T) {
	var s Stats
	if got := s.HitRate(); got != 0 {
		t.Errorf("HitRate = %v, want 0", got)
	}
}

func TestPolicyNilSafe(t *testing.T) {
	var s *Stats
	s.RecordHit()   // must not panic
	s.RecordMiss()  // must not panic
	s.RecordEvict() // must not panic
	if s.HitRate() != 0 {
		t.Errorf("nil *Stats HitRate = %v, want 0", s.HitRate())
	}
}
