package components

import (
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestCodeEditorShapesOnlyEditedLines(t *testing.T) {
	f := newCodeFixture("aא\nbב\ncג\ndד")
	engine := &countingShapedEngine{TextEngine: gfx.ReferenceTextEngine()}
	f.canvas.SetTextEngine(engine)
	f.snapshot.ShapedBidi = true
	f.paint()
	if engine.calls != 4 {
		t.Fatalf("fixture shaped %d lines", engine.calls)
	}
	for _, tc := range []struct {
		value string
		want  int
	}{
		{"aא\nbbב\ncג\ndד", 1},
		{"aא\nxב\ncג\ndד", 1},
		{"aא\nyב\ncג\ndד", 1},
		{"aא\nyב\nnewא\ncג\ndד", 2},
		{"aא\nyב\ncג\ndד", 1},
		{"aא\nyב\ncג\ndד!", 1},
	} {
		engine.calls = 0
		f.snapshot.Value = tc.value
		f.paint()
		if engine.calls != tc.want {
			t.Errorf("edit to %q shaped %d rows, want %d", tc.value, engine.calls, tc.want)
		}
		for _, r := range f.editor.rows {
			if got := f.editor.shaping.rows[r.start].value; got != tc.value[r.start:r.end] {
				t.Fatalf("stale shaped label %q in %q", got, tc.value)
			}
		}
	}
}

func TestCodeEditorLongRowScrolledSelection(t *testing.T) {
	const n = 1 << 16
	f := newCodeFixture(strings.Repeat("x", n) + "end")
	f.snapshot.Caret = n + 3
	f.snapshot.SelectionStart = n
	f.snapshot.SelectionEnd = n + 3
	f.snapshot.ShowWhitespace = true
	f.paint()
	if f.editor.ScrollX() == 0 {
		t.Fatal("did not scroll to end")
	}
	labels := f.canvas.Texts()
	if len(labels) != 1 || !strings.HasSuffix(labels[0].Value, "end") {
		t.Fatalf("labels at end %d", len(labels))
	}
	runs := f.canvas.TextRuns(labels[0])
	if len(runs) != 2 || runs[1].Bytes != 3 || runs[1].Color != f.theme.SelectionForeground {
		t.Fatalf("wrong selection %+v", runs)
	}
	bounds := labels[0].Bounds
	if at, ok := f.editor.OffsetAt(gfx.Point{X: bounds.X + bounds.Width - 2*f.editor.cellWidth, Y: bounds.Y + 2}); !ok || at != n+1 {
		t.Fatalf("hit at end = %d, %v", at, ok)
	}
}

func FuzzCodeEditorLocalLayout(f *testing.F) {
	f.Add("abc\r\nxyz", "a\rX\nxyz", uint8(4))
	f.Add("a\r!\nx", "a\r\nx", uint8(0))
	f.Add("abcdef", "abc\t界é👩‍💻", uint8(7))
	f.Add("a\nb\nc", "a\nxy\nb\nc", uint8(0))
	f.Add("aa\nbb\ncc", "aa\nbb\r\ncc", uint8(8))
	f.Fuzz(func(t *testing.T, a, b string, options uint8) {
		if len(a)+len(b) > 2048 {
			return
		}
		var live CodeEditor
		wrap := options&1 != 0
		cols := 1 + int(options>>3)
		var reps []CodeRepresentation
		if options&2 != 0 {
			reps = []CodeRepresentation{{Character: 'x', Label: "XX"}, {Character: '界', Label: ""}}
		}
		for _, v := range []string{a, b, a} {
			live.fitWithRepresentations(v, cols, wrap, 4, nil, reps)
			live.measureIndents()
			var fresh CodeEditor
			fresh.fitWithRepresentations(v, cols, wrap, 4, nil, reps)
			fresh.measureIndents()
			if live.lineCount != fresh.lineCount || live.widest != fresh.widest || len(live.rows) != len(fresh.rows) || !slices.Equal(live.indents, fresh.indents) {
				t.Fatalf("layout differs %q -> %q", a, b)
			}
			for i, row := range live.rows {
				other := fresh.rows[i]
				if row.start != other.start || row.end != other.end || row.cells != other.cells || row.line != other.line || row.lineStart != other.lineStart || live.rowText(row) != fresh.rowText(other) {
					t.Fatalf("row %d differs %+v vs %+v", i, row, other)
				}
				if len(reps) == 0 {
					line := v[row.start:row.end]
					for _, at := range []int{0, len(line) / 2, len(line)} {
						if got, want := live.columnOf(row, int(row.start)+at), gridColumn(line, at, 4); got != want {
							t.Fatalf("column at %d = %d, want %d", at, got, want)
						}
					}
				}
			}
		}
	})
}

func BenchmarkCodeEditorLocalEdit(b *testing.B) {
	for _, tc := range []struct{ name, base, edited string }{
		{"long", strings.Repeat("x", 1<<20), strings.Repeat("x", 1<<20) + "a"},
		{"lines", strings.Repeat("key: value\n", 100000), "x" + strings.Repeat("key: value\n", 100000)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			f := newCodeFixture(tc.base)
			f.snapshot.LineNumbers = true
			f.snapshot.Caret = len(tc.base)
			f.paint()
			b.ReportAllocs()
			for b.Loop() {
				if len(f.snapshot.Value) == len(tc.base) {
					f.snapshot.Value = tc.edited
				} else {
					f.snapshot.Value = tc.base
				}
				f.snapshot.Caret = len(f.snapshot.Value)
				f.paint()
			}
		})
	}
}

func TestCodeEditorFirstLayoutReservesRows(t *testing.T) {
	value := strings.Repeat("hello world\n", 8192)
	allocs := testing.AllocsPerRun(5, func() {
		var e CodeEditor
		e.fit(value, 80, false, 4)
		if e.LineCount() != 8193 {
			t.Fatal(e.LineCount())
		}
	})
	if allocs > 3 {
		t.Fatalf("initial layout grew the row table repeatedly: %g allocations", allocs)
	}
}

func BenchmarkCodeEditorOpenLines(b *testing.B) {
	value := strings.Repeat("hello world\n", 100000)
	b.ReportAllocs()
	for b.Loop() {
		var e CodeEditor
		e.fit(value, 80, false, 4)
		if e.LineCount() != 100001 {
			b.Fatal(e.LineCount())
		}
	}
}

// A fold outside the old document can become valid on a later edit.
func TestCodeEditorRechecksFoldAfterDocumentGrowth(t *testing.T) {
	f := newCodeFixture("a")
	f.snapshot.FoldedLines = []CodeEditorFoldRange{{Header: 0, LastLine: 2}}
	f.paint()
	f.snapshot.Value = "a\nb\nc\nd"
	f.paint()
	if len(f.editor.rows) != 2 || f.editor.rows[1].line != 3 {
		t.Fatalf("invalidated fold did not activate: %+v", f.editor.rows)
	}
}

// This has a representation table but no expanded
// glyphs in the long line. Keep the caret at the far edge after each edit.
func BenchmarkCodeEditorUnicodeTail(b *testing.B) {
	value := strings.Repeat("中文a", 45000)
	f := newCodeFixture(value)
	f.snapshot.Representations = []CodeRepresentation{{Character: 1, Label: "SOH"}}
	f.snapshot.ShapedBidi = true
	f.snapshot.LineNumbers = true
	f.snapshot.Caret = len(value)
	f.paint()
	edited := value + "猫"
	b.ReportAllocs()
	for b.Loop() {
		if len(f.snapshot.Value) == len(value) {
			f.snapshot.Value = edited
		} else {
			f.snapshot.Value = value
		}
		f.snapshot.Caret = len(f.snapshot.Value)
		f.paint()
	}
}

func TestCodeEditorScrolledRunsMatchFullWalk(t *testing.T) {
	for _, line := range []string{"0123 abc 789", "x中💻 y猫é界", "aבc🧑‍💻 g", "éééx̐", "x\tab 界", "́a👩‍💻éz", "a\x01b\xffc"} {
		for _, reps := range [][]CodeRepresentation{nil, {{Character: 1, Label: "SOH"}, {Character: 'x', Label: "x!"}}} {
			var e CodeEditor
			e.fitWithRepresentations(line, 80, false, 4, nil, reps)
			row := e.rows[0]
			for x := 0; x <= int(row.cells)+2; x++ {
				spec := gridRunSpec{tabWidth: 4, firstColumn: x, lastColumn: x + 3, representations: reps, selectionStart: 2, selectionEnd: 7, selectionForeground: gfx.RGB(1, 2, 3)}
				want, a, b, c, d := gridRuns(nil, line, &spec)
				spec.skipBytes, spec.skipCells = row.skipColumns(line, x)
				got, i, j, k, l := gridRuns(nil, line, &spec)
				if !slices.Equal(got, want) || a != i || b != j || c != k || d != l {
					t.Fatalf("at %d in %q got %d:%d [%d:%d] %+v, want %d:%d [%d:%d] %+v", x, line, i, j, k, l, got, a, b, c, d, want)
				}
			}
		}
	}
}

func TestCodeEditorGutterTracksMultilineEdits(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		f := newCodeFixture("")
		f.snapshot.Wrap = wrap
		f.snapshot.LineNumbers = true
		prefix := strings.Repeat("x\r\n", 98)
		for _, suffix := range []string{"tail", "t\nail", "t\nai\nl", "tail", "中文\r\n", "end", ""} {
			f.snapshot.Value = prefix + suffix
			f.paint()
			fresh := newCodeFixture(f.snapshot.Value)
			fresh.snapshot = f.snapshot
			fresh.paint()
			if f.editor.LineCount() != 99+strings.Count(suffix, "\n") || f.editor.content != fresh.editor.content {
				t.Fatalf("gutter with suffix %q: lines=%d content=%v want %v", suffix, f.editor.LineCount(), f.editor.content, fresh.editor.content)
			}
		}
	}
}
