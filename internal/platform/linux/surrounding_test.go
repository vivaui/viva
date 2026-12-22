package linux

import (
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/internal/platform"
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

func TestIndexedSurroundingMatchesScan(t *testing.T) {
	e := text.NewEditor(strings.Repeat("中😀ab\n", 5000))
	for _, at := range []int{0, 512, 13000, 24999} {
		e.MoveTo(at, false)
		e.SetMarkedText("输入😀", text.Range{Start: 1, End: 2})
		indexed := platform.EditorState(e)
		plain := surroundingState{Value: indexed.Value, Selection: indexed.Selection, Composition: indexed.Composition, Composing: indexed.Composing}
		if surroundingOf(indexed) != surroundingOf(plain) {
			t.Fatalf("different composition context at %d", at)
		}
		e.CancelComposition()
	}
}

func TestSurroundingMalformedAndOversizedDeletion(t *testing.T) {
	w := surroundingOf(surroundingState{Value: "a\xff\xffb", Selection: text.Range{Start: 3, End: 3}})
	if w.Text != "a��b" || w.Cursor != 3 {
		t.Fatal("malformed bytes shifted the caret", w)
	}
	if _, ok := w.fieldRange(0, math.MaxInt); ok {
		t.Fatal("accepted overflowing deletion")
	}
}

func BenchmarkIndexedSurrounding(b *testing.B) {
	e := text.NewEditor(strings.Repeat("a", 1<<20))
	e.MoveTo(1<<19, false)
	e.SetMarkedText("拼音", text.Range{Start: 1, End: 1})
	_ = e.String()
	b.ReportAllocs()
	for b.Loop() {
		s := platform.EditorState(e)
		if len(surroundingOf(s).Text) != 2*surroundingLimit {
			b.Fatal("bad window")
		}
	}
}
