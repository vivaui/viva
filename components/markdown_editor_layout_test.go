package components

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
)

func layoutEditorMarkdown(t *testing.T, style MarkdownStyle, source string, width float32) (*MarkdownView, float32) {
	t.Helper()
	var doc markdown.Document
	doc.Parse(source)
	view := new(MarkdownView)
	return view, view.Layout(new(gfx.Canvas), style, &doc, width)
}

func sameLength(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }

func TestMarkdownCodeLineHeight(t *testing.T) {
	const source = "```go\na\nb\nc\n```"
	style := MarkdownStyle{Size: 14, LineHeight: 22, CodePadY: 5, CodeLineHeight: 30}
	view, height := layoutEditorMarkdown(t, style, source, 400)
	if want := float32(3*30 + 2*5); !sameLength(height, want) {
		t.Fatalf("three lines are %v high, want %v", height, want)
	}
	first, second := view.pieces[0], view.pieces[1]
	if !sameLength(second.y-first.y, 30) || !sameLength(first.h, 30) {
		t.Fatalf("lines at %v and %v, %v high", first.y, second.y, first.h)
	}
	// It never squeezes the font.
	style.CodeLineHeight = 1
	_, squeezed := layoutEditorMarkdown(t, style, source, 400)
	style.CodeLineHeight = 0
	_, natural := layoutEditorMarkdown(t, style, source, 400)
	if !sameLength(squeezed, natural) {
		t.Fatalf("a small line height gave %v, want the font's own %v", squeezed, natural)
	}
}

func TestMarkdownTableGeometryAndPadding(t *testing.T) {
	const source = "Intro\n\n| a | b |\n| - | - |\n| c | d |\n\n> | q |\n> | - |"
	style := MarkdownStyle{Size: 14, LineHeight: 24, FillTables: true, CellPadX: 13, CellPadY: 6}
	view, _ := layoutEditorMarkdown(t, style, source, 400)
	table, ok := view.Table(1, MarkdownTable{})
	if !ok {
		t.Fatal("block 1 is not a table")
	}
	if len(table.Columns) != 3 || !sameLength(table.Columns[0], 0) || !sameLength(table.Columns[2], 400) {
		t.Fatalf("columns = %v", table.Columns)
	}
	if len(table.Rows) != 3 || !sameLength(table.Rows[1]-table.Rows[0], 24+2*6) || !sameLength(table.Rows[2]-table.Rows[1], 24+2*6) {
		t.Fatalf("rows = %v", table.Rows)
	}
	if b := table.Bounds; !sameLength(b.Y, table.Rows[0]) || !sameLength(b.Bottom(), table.Rows[2]) || !sameLength(b.Width, 400) {
		t.Fatalf("bounds = %v", b)
	}
	for _, piece := range view.pieces {
		if piece.text == "d" && (!sameLength(piece.x, table.Columns[1]+13) || !sameLength(piece.y, table.Rows[1]+6)) {
			t.Fatalf("d is at %v,%v in a cell at %v,%v", piece.x, piece.y, table.Columns[1], table.Rows[1])
		}
	}
	quoted, ok := view.Table(2, table)
	if !ok || len(quoted.Columns) != 2 || quoted.Columns[0] <= 0 {
		t.Fatalf("quoted table = %+v, %v", quoted, ok)
	}
	for _, block := range []int{-1, 0, 3} {
		if _, ok := view.Table(block, MarkdownTable{}); ok {
			t.Fatalf("block %d reports a table", block)
		}
	}
}

func TestMarkdownTextAlign(t *testing.T) {
	view, _ := layoutEditorMarkdown(t, MarkdownStyle{Size: 14, LineHeight: 20, TextAlign: markdown.AlignCenter}, "middle\n\n- item", 400)
	middle := view.pieces[0]
	if left, right := middle.x, 400-middle.x-middle.w; !sameLength(left, right) || left < 50 {
		t.Fatalf("the paragraph has %v left and %v right", left, right)
	}
	for _, piece := range view.pieces {
		if piece.text == "item" && piece.x > 50 {
			t.Fatalf("the list item moved to %v", piece.x)
		}
	}
}

func TestMarkdownSizedAndRaisedSpan(t *testing.T) {
	const size, raise = 9, 5
	style := MarkdownStyle{Size: 16, LineHeight: 24, DecorateSpan: func(span markdown.Span) (MarkdownSpanDecoration, bool) {
		if span.Style&markdown.Bold == 0 {
			return MarkdownSpanDecoration{}, false
		}
		return MarkdownSpanDecoration{Fill: gfx.RGB24(1), PadX: 3, PadY: 2, Size: size, Raise: raise}, true
	}}
	view, height := layoutEditorMarkdown(t, style, "note **12** end", 400)
	if !sameLength(height, 24) {
		t.Fatalf("the line grew to %v", height)
	}
	var base, mark, after *mdPiece
	for i := range view.pieces {
		switch p := &view.pieces[i]; p.text {
		case "note":
			base = p
		case "12":
			mark = p
		case "end":
			after = p
		}
	}
	if base == nil || mark == nil || after == nil {
		t.Fatalf("pieces = %+v", view.pieces)
	}
	if mark.size != size || !sameLength(base.y-mark.y, raise) || !sameLength(after.y, base.y) {
		t.Fatalf("mark %+v, text at %v", mark, base.y)
	}
	want := new(gfx.Canvas).TextWidthStyle("12", gfx.TextStyle{Size: size, Weight: gfx.WeightSemibold})
	if !sameLength(mark.w, want+2*3) {
		t.Fatalf("mark is %v wide, want its own size's %v and the padding", mark.w, want)
	}
	box := view.boxes[0]
	if !sameLength(box.h, size*1.5+2*2) || !sameLength(box.y+box.h/2, mark.y+mark.h/2) {
		t.Fatalf("box %+v around %+v", box, mark)
	}
}

func TestMarkdownImageOnBaseline(t *testing.T) {
	const line = 24
	canvas := new(gfx.Canvas)
	baseline := canvas.LabelBaseline(gfx.Rect{Height: line}, gfx.TextStyle{Size: 16})
	layout := func(source string, height int, descent float32) (*MarkdownView, float32) {
		return layoutEditorMarkdown(t, MarkdownStyle{
			Size: 16, LineHeight: line,
			Image:        func(string) (gfx.Bitmap, bool) { return gfx.Bitmap{Width: 10, Height: height}, true },
			ImageDescent: func(string) (float32, bool) { return descent, true },
		}, source, 400)
	}
	// It fits: the line stays as it is and the image stands on the text's baseline.
	view, height := layout("a ![x](x) b", 12, 3)
	if !sameLength(height, line) || !sameLength(view.images[0].y+12-3, baseline) {
		t.Fatalf("line %v, image bottom %v, baseline %v", height, view.images[0].y+12, baseline)
	}
	// It is taller than the line on both sides: the text moves down with it.
	view, height = layout("- a ![x](x) b\n- c", 60, 20)
	image := view.images[0]
	if !sameLength(image.y, 0) {
		t.Fatalf("the image is at %v, over the top of the line", image.y)
	}
	for _, piece := range view.pieces[:2] {
		if !sameLength(piece.y+baseline, image.y+60-20) {
			t.Fatalf("%q has its baseline at %v, the image at %v", piece.text, piece.y+baseline, image.y+40)
		}
	}
	if second := view.rowSpans[1]; second.y < image.y+60 {
		t.Fatalf("the next line at %v covers the image, which ends at %v", second.y, image.y+60)
	}
}

// A document that grew lays out like one laid out at once, and a changed option
// is not taken for the old layout.
func TestMarkdownEditorLayoutAppend(t *testing.T) {
	const first = "Text **b**\n\n| a | b |\n| - | - |\n| c | d |\n\n```\nx\n"
	const whole = first + "y\n```\n\ntail"
	style := MarkdownStyle{Size: 14, LineHeight: 22, CodeLineHeight: 26, CellPadX: 11, CellPadY: 7, TextAlign: markdown.AlignRight}
	canvas := new(gfx.Canvas)
	var doc markdown.Document
	grown := new(MarkdownView)
	doc.Parse(first)
	grown.Layout(canvas, style, &doc, 300)
	doc.Parse(whole)
	for _, change := range []func(*MarkdownStyle){
		func(*MarkdownStyle) {},
		func(s *MarkdownStyle) { s.CodeLineHeight = 31 },
		func(s *MarkdownStyle) { s.CellPadY = 2 },
		func(s *MarkdownStyle) { s.TextAlign = markdown.AlignLeft },
	} {
		change(&style)
		got := grown.LayoutAppend(canvas, style, &doc, 300)
		fresh := new(MarkdownView)
		want := fresh.Layout(canvas, style, &doc, 300)
		if !sameLength(got, want) || len(grown.pieces) != len(fresh.pieces) || len(grown.tableEdges) != len(fresh.tableEdges) {
			t.Fatalf("append gave %v with %d pieces, want %v with %d", got, len(grown.pieces), want, len(fresh.pieces))
		}
		for i := range fresh.pieces {
			if a, b := grown.pieces[i], fresh.pieces[i]; !sameLength(a.x, b.x) || !sameLength(a.y, b.y) {
				t.Fatalf("piece %q at %v,%v, want %v,%v", b.text, a.x, a.y, b.x, b.y)
			}
		}
	}
}

func TestMarkdownHighlightReadsTabbedLines(t *testing.T) {
	const source = "```go\n\treturn 1\tnil\n```"
	var seen string
	style := MarkdownStyle{Size: 14, Highlight: func(_, line string, dst []MarkdownCodeRun) []MarkdownCodeRun {
		seen = line
		return append(dst, MarkdownCodeRun{Start: 1, End: 7, Class: CodeKeyword}, MarkdownCodeRun{Start: 10, End: 13, Class: CodeString})
	}}
	view, _ := layoutEditorMarkdown(t, style, source, 400)
	if seen != "\treturn 1\tnil" {
		t.Fatalf("asked about %q", seen)
	}
	piece := view.pieces[0]
	colored := map[MarkdownCodeClass]string{}
	at := 0
	for _, run := range view.runs[piece.runLo:piece.runHi] {
		end := at + int(run.bytes)
		colored[run.class] += piece.text[at:end]
		at = end
	}
	if colored[CodeKeyword] != "return" || colored[CodeString] != "nil" {
		t.Fatalf("colored %q in %q", colored, piece.text)
	}
}

func TestMarkdownLeadAndMissingImage(t *testing.T) {
	const lead = 20
	style := MarkdownStyle{
		Size:  14,
		Image: func(string) (gfx.Bitmap, bool) { return gfx.Bitmap{}, false },
		DecorateSpan: func(sp markdown.Span) (MarkdownSpanDecoration, bool) {
			return MarkdownSpanDecoration{Lead: lead}, sp.Image != ""
		},
	}
	const source = "ab ![alternate text](x.png) cd"
	view, _ := layoutEditorMarkdown(t, style, source, 600)
	style.DecorateSpan = nil
	plain, _ := layoutEditorMarkdown(t, style, source, 600)
	if len(view.pieces) != 3 || len(plain.pieces) != 3 {
		t.Fatalf("%d and %d pieces, want 3", len(view.pieces), len(plain.pieces))
	}
	for i, want := range []float32{0, lead, lead} {
		if got := view.pieces[i].x - plain.pieces[i].x; !sameLength(got, want) {
			t.Fatalf("%q moved by %v, want %v", view.pieces[i].text, got, want)
		}
	}
	if !sameLength(view.pieces[1].w, plain.pieces[1].w) {
		t.Fatalf("the text is %v wide, want %v", view.pieces[1].w, plain.pieces[1].w)
	}
	// The room wraps with the text and is never left out of the line's width.
	style.DecorateSpan = func(sp markdown.Span) (MarkdownSpanDecoration, bool) {
		return MarkdownSpanDecoration{Lead: lead}, sp.Image != ""
	}
	for width := float32(60); width < 260; width += 7 {
		view, _ = layoutEditorMarkdown(t, style, source, width)
		first := true
		for _, p := range view.pieces {
			if p.x+p.w > width+0.5 && len(p.text) > 1 {
				t.Fatalf("width %v: %q ends at %v", width, p.text, p.x+p.w)
			}
			if first && p.deco != 0 {
				first = false
				if p.x < lead {
					t.Fatalf("width %v: %q starts at %v", width, p.text, p.x)
				}
			}
		}
	}
}

func TestMarkdownImageAlign(t *testing.T) {
	bitmap := gfx.Bitmap{ID: 1, Width: 100, Height: 20, Pix: make([]byte, 100*20*4)}
	style := MarkdownStyle{Size: 14, ImageAlign: markdown.AlignCenter, Image: func(string) (gfx.Bitmap, bool) { return bitmap, true }}
	alone, _ := layoutEditorMarkdown(t, style, "![a](x.png)", 400)
	if !sameLength(alone.images[0].x, 150) {
		t.Fatalf("an image alone is at %v, want 150", alone.images[0].x)
	}
	mixed, _ := layoutEditorMarkdown(t, style, "text ![a](x.png)", 400)
	if mixed.pieces[0].x != 0 {
		t.Fatalf("a line with text moved to %v", mixed.pieces[0].x)
	}
}
func TestMarkdownMixedImagesKeepLinksAndUnderlinesOnTheImages(t *testing.T) {
	const text = "[![photo](photo.png)](https://example.com/photo) [![formula](formula.png)](https://example.com/formula)"
	style := MarkdownStyle{
		Size: 16, LineHeight: 24,
		Image: func(name string) (gfx.Bitmap, bool) {
			const width = 16
			height := 14
			if name == "formula.png" {
				height = 60
			}
			return gfx.Bitmap{Width: width, Height: height, Stride: width * 4, Pix: make([]byte, width*height*4)}, true
		},
		ImageDescent: func(name string) (float32, bool) { return 8, name == "formula.png" },
	}
	view, _ := layoutEditorMarkdown(t, style, text, 400)
	paint := MarkdownPaint{X: 10, Y: 10, Links: gfx.Scope(9), Look: MarkdownLookFor(gfx.LightTheme())}
	for i, destination := range []string{"https://example.com/photo", "https://example.com/formula"} {
		var canvas gfx.Canvas
		canvas.SetInteraction(paint.Links.At(i), gfx.ID{}, gfx.ID{}, false)
		view.Paint(&canvas, paint)
		hits, images := canvas.Hits(), canvas.Images()
		if len(hits) != 2 || len(images) != 2 || view.Link(i) != destination {
			t.Fatalf("expected two linked images, got %d hits and %d images", len(hits), len(images))
		}
		if hit, image := hits[i].Bounds, images[i].Bounds; hit != image {
			t.Fatalf("%s hit at %v, want image bounds %v", destination, hit, image)
		}
		image := images[i].Bounds
		want := gfx.Rect{X: image.X, Y: image.Bottom() - 1, Width: image.Width, Height: 1}
		if got := canvas.Rectangles(); len(got) != 1 || got[0].Bounds != want {
			t.Fatalf("%s underline = %v, want an underline at %v", destination, got, want)
		}
	}
}

func TestMarkdownDecorationPaintsPastTableBounds(t *testing.T) {
	for _, test := range []struct {
		name, content string
		raise         float32
	}{
		{"above", "| **mark** | value |\n| --- | --- |\n| body | text |", 24},
		{"below", "| header | value |\n| --- | --- |\n| **mark** | text |", -24},
	} {
		t.Run(test.name, func(t *testing.T) {
			fill := gfx.RGB(160, 95, 12)
			style := MarkdownStyle{
				Size: 16, LineHeight: 24,
				DecorateSpan: func(span markdown.Span) (MarkdownSpanDecoration, bool) {
					return MarkdownSpanDecoration{Fill: fill, Raise: test.raise, Size: 14, PadY: 2}, span.Style&markdown.Bold != 0
				},
			}
			view, height := layoutEditorMarkdown(t, style, test.content, 400)
			style.DecorateSpan = nil
			if _, plainHeight := layoutEditorMarkdown(t, style, test.content, 400); height != plainHeight {
				t.Fatalf("decoration changed the table height from %v to %v", plainHeight, height)
			}
			origin := float32(40)
			clipY := origin - 7
			if test.raise < 0 {
				clipY = origin + height + 4
			}
			var canvas gfx.Canvas
			view.Paint(&canvas, MarkdownPaint{Y: origin, Clip: gfx.Rect{Y: clipY, Width: 400, Height: 3}})
			for _, rectangle := range canvas.Rectangles() {
				if rectangle.Color == fill {
					return
				}
			}
			t.Fatalf("decoration is missing in clip above or below the nominal table: y=%v", clipY)
		})
	}
}

func TestMarkdownOffsetAtFindsRaisedAndLoweredTextAcrossRows(t *testing.T) {
	for _, raise := range []float32{34, -34} {
		style := MarkdownStyle{
			Size: 16, LineHeight: 24,
			DecorateSpan: func(span markdown.Span) (MarkdownSpanDecoration, bool) {
				return MarkdownSpanDecoration{Size: 14, Raise: raise}, span.Style&markdown.Bold != 0
			},
		}
		view, height := layoutEditorMarkdown(t, style, "short\n\nanother row with a **wide marking** a tail\n\nlast row", 400)
		view.Paint(new(gfx.Canvas), MarkdownPaint{})
		for y := float32(0); y <= height; y += 2 {
			for x := float32(0); x <= 300; x += 2 {
				point := gfx.Point{X: x, Y: y}
				got, ok := view.OffsetAt(point)
				want, wantOK := linearOffsetAtReference(view, point)
				if got != want || ok != wantOK {
					t.Fatalf("raise %v: OffsetAt(%v) = (%d, %v), want linear (%d, %v)", raise, point, got, ok, want, wantOK)
				}
			}
		}
	}
}
