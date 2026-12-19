package linux

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
)

func TestSurroundingCutsOnlyPreeditAndMapsBothSides(t *testing.T) {
	for _, n := range []int{0, 1, surroundingLimit - 1, surroundingLimit, surroundingLimit + 1, 1 << 15} {
		for _, m := range []int{0, 1, surroundingLimit + 20} {
			before, after := strings.Repeat("🙂", n), strings.Repeat("乙", m)
			state := surroundingState{Value: before + "拼音" + after, Composing: true, Composition: text.Range{Start: n, End: n + 2}}
			window := surroundingOf(state)
			left, right := min(n, surroundingLimit), min(m, surroundingLimit)
			want := strings.Repeat("🙂", left) + strings.Repeat("乙", right)
			if window.Text != want || window.Cursor != left || window.Anchor != left || window.base != n-left || window.cutAt != left || window.cutLength != 2 {
				t.Fatalf("wrong surrounding text at %d,%d", n, m)
			}
			if r, ok := window.fieldRange(-1, 1); ok != (left > 0) || ok && r != (text.Range{Start: n - 1, End: n}) {
				t.Fatalf("before cut: %v %v", r, ok)
			}
			if r, ok := window.fieldRange(0, 1); ok != (right > 0) || ok && r != (text.Range{Start: n + 2, End: n + 3}) {
				t.Fatalf("after cut: %v %v", r, ok)
			}
			if _, ok := window.fieldRange(-1, 2); ok {
				t.Fatal("deletion crossed marked input")
			}
		}
	}
}

func BenchmarkSurroundingComposition(b *testing.B) {
	value := strings.Repeat("a", 1<<19) + "拼音" + strings.Repeat("b", 1<<19)
	state := surroundingState{Value: value, Composing: true, Composition: text.Range{Start: 1 << 19, End: 1<<19 + 2}}
	b.ReportAllocs()
	for b.Loop() {
		if window := surroundingOf(state); len(window.Text) != 2*surroundingLimit {
			b.Fatal(len(window.Text))
		}
	}
}
