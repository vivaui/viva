package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

func TestCodeEditorStyleReplacesTheThemesLook(t *testing.T) {
	fixture := newCodeFixture("one\ntwo three")
	style := &CodeEditorStyle{Flush: true, LineHeight: 30, NaturalPitch: true, CurrentLine: gfx.RGB(9, 1, 1), Selection: gfx.RGB(9, 2, 2), TextInset: 5}
	fixture.snapshot.Style = style
	fixture.snapshot.LineNumbers, fixture.snapshot.CurrentLine = true, true
	fixture.snapshot.Caret = 5
	fixture.paint()
	line := fixture.fills(style.CurrentLine)
	if len(line) == 0 || line[0].Y != fixture.bounds.Y+30 || line[0].Height != 30 || line[0].X != fixture.bounds.X {
		t.Fatalf("the current line is painted at %+v, want the second row of 30 from the left edge of the box", line)
	}
	pitch := fixture.canvas.MonoAdvance(fixture.theme.Metrics.FontSizeM, fixture.snapshot.MonoFace)
	from, _ := fixture.editor.OffsetBounds(4)
	to, _ := fixture.editor.OffsetBounds(13)
	if !near(to.X-from.X, 9*pitch) {
		t.Errorf("nine characters are %v wide, want %v", to.X-from.X, 9*pitch)
	}
	fixture.snapshot.SelectionStart, fixture.snapshot.SelectionEnd = 4, 7
	fixture.paint()
	if len(fixture.fills(style.CurrentLine)) != 0 {
		t.Error("the current line is marked while text is selected")
	}
	if len(fixture.fills(style.Selection)) == 0 || len(fixture.fills(fixture.theme.Selection)) != 0 {
		t.Error("the selection does not have the color of the style")
	}
}

func TestCodeEditorFlushStaysInALowBox(t *testing.T) {
	fixture := newCodeFixture("one")
	fixture.bounds.Height = 16
	fixture.snapshot.Style = &CodeEditorStyle{Flush: true, LineHeight: 16, Background: gfx.RGB(9, 8, 8)}
	fixture.paint()
	if box := fixture.fills(gfx.RGB(9, 8, 8)); len(box) != 1 || box[0] != fixture.bounds {
		t.Errorf("the editor fills %+v, want only its box %+v", box, fixture.bounds)
	}
}

func TestCodeEditorStyleScrollsPastTheEnd(t *testing.T) {
	fixture := newCodeFixture("one\ntwo\nthree")
	fixture.snapshot.Style = &CodeEditorStyle{Flush: true, LineHeight: 20, ScrollPastEnd: true}
	fixture.paint()
	fixture.editor.SetScrollY(1000)
	fixture.paint()
	last, _ := fixture.editor.OffsetBounds(8)
	if last.Y != fixture.bounds.Y {
		t.Errorf("the last line is at %v, want the top of the box at %v", last.Y, fixture.bounds.Y)
	}
}

func TestCodeEditorOffsetBoundsFollowsWrapAndScroll(t *testing.T) {
	fixture := newCodeFixture("abcdefgh\nlast")
	if _, ok := fixture.editor.OffsetBounds(0); ok {
		t.Fatal("there are bounds before the first paint")
	}
	fixture.bounds.Width = fixture.widthFor(4)
	fixture.snapshot.Wrap = true
	for _, offset := range []int{0, 2, 4, 6, 9, 11} {
		fixture.snapshot.Caret = offset
		fixture.paint()
		caret, _ := fixture.editor.CaretBounds()
		got, ok := fixture.editor.OffsetBounds(offset)
		if !ok || !near(got.X, caret.X) || got.Y != caret.Y || got.Height != caret.Height {
			t.Errorf("offset %d is at %+v, but the caret there at %+v", offset, got, caret)
		}
	}
	fixture.bounds.Height = 40
	fixture.paint()
	fixture.editor.SetScrollY(0)
	before, _ := fixture.editor.OffsetBounds(0)
	fixture.editor.SetScrollY(10)
	fixture.paint()
	if after, _ := fixture.editor.OffsetBounds(0); after.Y != before.Y-10 {
		t.Errorf("scrolling by 10 moved the text from %v to %v", before.Y, after.Y)
	}
}

func TestCodeEditorFrameCoversTheWidestLine(t *testing.T) {
	fixture := newCodeFixture("SELECT 1;\n  FROM a_long_table\nWHERE x; tail")
	color := gfx.RGB(9, 3, 3)
	fixture.snapshot.Frames = []CodeEditorFrame{{Span: text.Span{Start: 10, End: 36}, Color: color}}
	fixture.paint()
	parts := decorationTriangles(fixture, color)
	if len(parts) == 0 {
		t.Fatal("no frame is painted")
	}
	low, high := parts[0].Points[0], parts[0].Points[0]
	for _, part := range parts {
		for _, point := range part.Points {
			low = gfx.Point{X: min(low.X, point.X), Y: min(low.Y, point.Y)}
			high = gfx.Point{X: max(high.X, point.X), Y: max(high.Y, point.Y)}
		}
	}
	first, _ := fixture.editor.OffsetBounds(10)
	widest, _ := fixture.editor.OffsetBounds(29)
	last, _ := fixture.editor.OffsetBounds(36)
	if !near(low.X, first.X-2) || !near(high.X, widest.X+2) {
		t.Errorf("the frame is from %v to %v, want two pixels outside of %v to %v", low.X, high.X, first.X, widest.X)
	}
	if low.Y < first.Y-2 || high.Y > last.Y+last.Height+2 {
		t.Errorf("the frame is from %v to %v, want it in the rows from %v to %v", low.Y, high.Y, first.Y, last.Y+last.Height)
	}
}

func TestCodeEditorGutterMarkerIconHasDiscAndBadge(t *testing.T) {
	fixture := newCodeFixture("one\ntwo")
	icon := gfx.Icon{}
	disc, hover, badge := gfx.RGB(9, 4, 4), gfx.RGB(9, 5, 5), gfx.RGB(9, 6, 6)
	marker := CodeEditorGutterMarker{Line: 1, ID: gfx.Item(7), Icon: &icon, Color: gfx.RGB(1, 1, 1), Background: disc, HoverBackground: hover, Badge: badge}
	fixture.snapshot.MarkerGutter = true
	fixture.snapshot.GutterMarkers = []CodeEditorGutterMarker{marker}
	fixture.paint()
	if len(fixture.fills(disc)) != 1 || len(fixture.fills(badge)) != 1 || len(fixture.fills(hover)) != 0 {
		t.Fatalf("disc %v, badge %v, hovered disc %v", fixture.fills(disc), fixture.fills(badge), fixture.fills(hover))
	}
}

func TestCodeEditorSquiggleStaysUnderItsText(t *testing.T) {
	fixture := newCodeFixture("SELECT nope")
	color := gfx.RGB(9, 7, 7)
	fixture.snapshot.Decorations = &CodeEditorDecorations{IndicatorLayers: []CodeEditorIndicatorLayer{
		{Spans: []text.Span{{Start: 7, End: 11}}, Color: color, Style: CodeEditorSquiggle},
	}}
	fixture.paint()
	from, _ := fixture.editor.OffsetBounds(7)
	to, _ := fixture.editor.OffsetBounds(11)
	dots := fixture.fills(color)
	if len(dots) == 0 {
		t.Fatal("no squiggle is painted")
	}
	for _, dot := range dots {
		if dot.X < from.X-1 || dot.X+dot.Width > to.X+1 || dot.Y < from.Y || dot.Y+dot.Height > from.Y+from.Height+1 {
			t.Fatalf("the squiggle reaches %+v outside of %v to %v", dot, from, to.X)
		}
	}
}
