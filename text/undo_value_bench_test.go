package text

import (
	"strings"
	"testing"
	"unsafe"
)

// Exercise local edits at the end of a 32 MiB all-LF document. The optional
// state retains the same fixed storage regardless of document or line count.
func BenchmarkUndoValue32MiB(b *testing.B) {
	value := strings.Repeat("\n", 32<<20)
	for _, tracked := range []bool{false, true} {
		b.Run(map[bool]string{false: "default", true: "tracked"}[tracked], func(b *testing.B) {
			editor := NewEditor(value)
			options := ReplaceRangesOptions{RequireUndo: true}
			after := uint64(2)
			if tracked {
				editor.TrackUndoValue(1)
				options.AfterUndoValue = &after
			}
			edits := []Replacement{{Range: Range{Start: editor.RuneCount() - 1, End: editor.RuneCount()}, Text: "\r\n"}}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if err := editor.ReplaceRangesWith(edits, options); err != nil || !editor.Undo() || !editor.Redo() || !editor.Undo() {
					b.Fatal("local batch lost native Undo/Redo", err)
				}
			}
			b.ReportMetric(float64(unsafe.Sizeof(historyEdit{})), "unit-bytes")
			if tracked {
				b.ReportMetric(float64(unsafe.Sizeof(undoValueState{})), "metadata-bytes")
			}
		})
	}
}
