package platform

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
)

func TestSnapshotIndexFollowsEditsAndSelection(t *testing.T) {
	e := text.NewEditor(strings.Repeat("a😀中\r\nb\u2028c\u0085d\v\f", 1200))
	for _, sel := range []text.Range{{Start: 7800, End: 7890}, {Start: 5511, End: 5500}, {Start: 1, End: 1}, {Start: 11257, End: 11257}} {
		e.SetSelection(sel)
		saved := EditorState(e)
		e.SetMarkedText("拼😀音", text.Range{Start: 1, End: 2})
		marked := EditorState(e)
		e.Insert("echo中文")
		stale := saved
		stale.Value = strings.Repeat("a", len(saved.Value))
		for _, s := range []TextState{saved, marked, EditorState(e), stale} {
			if s.RuneCount() != utf8.RuneCountInString(s.Value) {
				t.Fatal("stale rune count")
			}
			for _, at := range []int{-10, 0, 1, sel.Start - 20, sel.Start, sel.End, sel.End + 20, s.RuneCount(), s.RuneCount() + 99} {
				i, j, k := s.TextLine(s.Value, at)
				a, b, c := TextLine(s.Value, at)
				if i != a || j != b || k != c {
					t.Fatalf("line at %d: %d,%d,%d instead of %d,%d,%d", at, i, j, k, a, b, c)
				}
				for _, r := range []text.Range{{Start: at, End: at + 512}, {Start: at, End: at - 3}} {
					x, y := s.ByteRange(r)
					u, v := text.ByteRange(s.Value, r)
					if x != u || y != v {
						t.Fatalf("range %+v: %d,%d want %d,%d", r, x, y, u, v)
					}
				}
			}
			if x, y, _ := s.TextLine("•••", 1); x != 0 || y != 9 {
				t.Fatal("index applied to secure display text")
			}
		}
	}
}

func BenchmarkEditorCaretLine(b *testing.B) {
	e := text.NewEditor(strings.Repeat("    return handler(request, response) // 中文注释😀\n", 27000))
	e.MoveTo(e.RuneCount()-18, false)
	b.ReportAllocs()
	for b.Loop() {
		s := EditorState(e)
		if _, _, first := s.TextLine(s.Value, s.Selection.End); first == 0 {
			b.Fatal(first)
		}
	}
}
