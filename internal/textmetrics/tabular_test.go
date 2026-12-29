package textmetrics

import (
	"testing"
)

func TestTabularNumsEqualizeDigits(t *testing.T) {
	const size = 14
	for _, weight := range []float32{0, 0.15, 0.23, 0.4} {
		prop1 := Width("11111", size, weight)
		prop4 := Width("44444", size, weight)
		if !(prop1 < prop4) {
			t.Fatalf("weight %g: proportional 11111 (%v) should be narrower than 44444 (%v)", weight, prop1, prop4)
		}
		tab1 := WidthTabular("11111", size, weight)
		tab4 := WidthTabular("44444", size, weight)
		if tab1 != tab4 {
			t.Fatalf("weight %g: tabular 11111 (%v) != 44444 (%v)", weight, tab1, tab4)
		}
		// Letters remain proportional in tabular mode.
		if got, want := WidthTabular("abc", size, weight), Width("abc", size, weight); got != want {
			t.Fatalf("weight %g: tabular changed non-digits: %v vs %v", weight, got, want)
		}
		// Caret, selection, offset and hit agree with tabular width.
		if got := CaretTabular("11111", size, weight, 5); got != tab1 {
			t.Fatalf("weight %g: CaretTabular end = %v, want %v", weight, got, tab1)
		}
		spans := SelectionTabular(nil, "11111", size, weight, 1, 3)
		if len(spans) != 1 || spans[0].X != WidthTabular("1", size, weight) || spans[0].Width != WidthTabular("11", size, weight) {
			t.Fatalf("weight %g: SelectionTabular = %+v", weight, spans)
		}
		mid := WidthTabular("11", size, weight)
		if off := OffsetAtTabular("11111", size, weight, mid); off != 2 {
			t.Fatalf("weight %g: OffsetAtTabular = %d, want 2", weight, off)
		}
		hit := HitAtTabular("11111", size, weight, mid)
		if hit.Offset != 2 || hit.X != mid {
			t.Fatalf("weight %g: HitAtTabular = %+v, want {2 %v}", weight, hit, mid)
		}
	}
}

func TestTabularNumsAllocateNothing(t *testing.T) {
	if allocs := testing.AllocsPerRun(100, func() {
		_ = WidthTabular("1234567890", 14, 0)
	}); allocs != 0 {
		t.Fatalf("WidthTabular allocated %v times", allocs)
	}
}
