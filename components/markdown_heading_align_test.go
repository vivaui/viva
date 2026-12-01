package components

import (
	"math"
	"testing"

	"github.com/vivaui/viva/markdown"
)

func TestMarkdownHeadingAlignmentCentersEachWrappedLine(t *testing.T) {
	view, _ := layoutMarkdown(t, "# Alpha Beta Gamma Delta", 100, MarkdownStyle{Size: 12, LineHeight: 20, HeadingAlign: markdown.AlignCenter})
	if len(view.rowSpans) < 2 {
		t.Fatal("heading did not wrap")
	}
	for _, row := range view.rowSpans {
		if row.pieceLo >= row.pieceHi {
			continue
		}
		left, right := float32(math.MaxFloat32), float32(0)
		for _, piece := range view.pieces[row.pieceLo:row.pieceHi] {
			left = min(left, piece.x)
			right = max(right, piece.x+piece.w)
		}
		if math.Abs(float64(left+right-100)) > 1 {
			t.Errorf("wrapped row not centered: left=%v right=%v", left, right)
		}
	}
}
