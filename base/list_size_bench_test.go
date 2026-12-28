package base

import "testing"

// A first viewport needs to position a few rows even for a large, mostly
// unmeasured data set. Include index construction in the measured work.
func BenchmarkListFirstViewport100K(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		var s ListState
		s.resize(100000)
		for i := 0; i < 40; i++ {
			s.measured(i, float32(20+i%7))
		}
		if s.top(40000) <= 0 {
			b.Fatal("missing estimated rows")
		}
	}
}

func BenchmarkListSeek100K(b *testing.B) {
	var s ListState
	s.resize(100000)
	for i := 0; i < 100000; i += 17 {
		s.measured(i, float32(20+i%7))
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i = (i + 1777) % 100000
		if got := s.rowAt(s.top(i) + 1); got != i {
			b.Fatalf("row %d became %d", i, got)
		}
	}
}
