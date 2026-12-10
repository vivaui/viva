package components

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
)

type markdownFaceEngine struct {
	gfx.TextEngine
	factor     float32
	generation uint32
}

func (engine *markdownFaceEngine) WidthFace(value string, style gfx.TextStyle) float32 {
	factor := engine.factor
	if style.Face == 0 {
		factor /= 2
	}
	return float32(utf8.RuneCountInString(value)) * style.Size * factor
}
func (engine *markdownFaceEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	return engine.WidthFace(value[:offset], style)
}
func (engine *markdownFaceEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	return append(dst, gfx.TextSpan{X: engine.CaretFace(value, style, start), Width: engine.WidthFace(value[start:end], style)})
}
func (engine *markdownFaceEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	for at := range value {
		if next := engine.CaretFace(value, style, at); next >= x {
			return gfx.TextHit{Offset: at, X: next}
		}
	}
	return gfx.TextHit{Offset: len(value), X: engine.WidthFace(value, style)}
}
func (engine *markdownFaceEngine) FontGeneration() uint32 { return engine.generation }

func TestMarkdownFontFaceReachesLayoutPaintCaretAndSelection(t *testing.T) {
	engine := &markdownFaceEngine{TextEngine: gfx.ReferenceTextEngine(), factor: 0.75}
	canvas := markdownCanvas()
	canvas.SetMeasurer(nil)
	canvas.SetTextEngine(engine)
	var document markdown.Document
	document.Parse("alpha *italic* **bold**\n\n- marker\n\n| cell |\n| --- |\n| value |\n\n`inline`\n\n```go\ncode\n```\n")
	style := MarkdownStyle{Size: 16, LineHeight: 24, Face: gfx.FontFamily("Test Serif"), CodeSize: 20, MonoFace: gfx.MonoClassic}
	var view MarkdownView
	view.Layout(canvas, style, &document, 400)
	view.Paint(canvas, MarkdownPaint{Look: MarkdownLookFor(gfx.LightTheme())})
	for _, piece := range view.pieces {
		if piece.mono {
			if piece.size != style.CodeSize {
				t.Fatalf("code size=%v want=%v", piece.size, style.CodeSize)
			}
			continue
		}
		want := engine.WidthFace(piece.text, gfx.TextStyle{Size: piece.size, Face: style.Face})
		if piece.plainLo >= 0 && abs32(piece.w-want) > 0.01 {
			t.Fatalf("piece %q width=%v want=%v", piece.text, piece.w, want)
		}
	}
	for _, label := range canvas.Texts() {
		if !label.Style.Mono && label.Style.Face != style.Face {
			t.Fatalf("painted %q with face=%v want=%v", label.Value, label.Style.Face, style.Face)
		}
	}
	caret, ok := view.CaretAt(2)
	if !ok || abs32(caret.X-24) > 0.01 {
		t.Fatalf("caret=%+v ok=%v", caret, ok)
	}
	if offset, ok := view.OffsetAt(gfx.Point{X: caret.X, Y: caret.Y + 1}); !ok || offset != 2 {
		t.Fatalf("hit offset=%d ok=%v", offset, ok)
	}
	canvas.Reset()
	look := MarkdownLookFor(gfx.LightTheme())
	view.Paint(canvas, MarkdownPaint{Look: look, Selection: base.TextRange{Anchor: 1, Focus: 3}})
	selected := false
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Color == look.Selection && rectangle.Bounds.X == 12 && rectangle.Bounds.Width == 24 {
			selected = true
		}
	}
	if !selected {
		t.Fatal("selection did not use the proportional face's metrics")
	}
}

func TestMarkdownAppendRelayoutsWhenFaceCodeSizeOrFontGenerationChanges(t *testing.T) {
	engine := &markdownFaceEngine{TextEngine: gfx.ReferenceTextEngine(), factor: 0.75}
	canvas := markdownCanvas()
	canvas.SetMeasurer(nil)
	canvas.SetTextEngine(engine)
	var document markdown.Document
	document.Parse("first paragraph\n\n```go\ncode\n```\n")
	style := MarkdownStyle{Size: 16, Face: gfx.FontFamily("Test Serif"), CodeSize: 18}
	var view MarkdownView
	view.Layout(canvas, style, &document, 160)
	for _, change := range []func(){
		func() { style.Face = 0 },
		func() { style.CodeSize = 25 },
		func() { engine.factor = 1.25; engine.generation++ },
	} {
		change()
		view.LayoutAppend(canvas, style, &document, 160)
		var fresh MarkdownView
		fresh.Layout(canvas, style, &document, 160)
		if view.Height() != fresh.Height() || !reflect.DeepEqual(view.pieces, fresh.pieces) {
			t.Fatal("append layout kept geometry from an earlier font or code size")
		}
	}
}

func TestMarkdownTabWidthKeepsPaintHitSelectionAndSourceConsistent(t *testing.T) {
	canvas := markdownCanvas()
	var document markdown.Document
	document.Parse("```go\na\tb\n```\n")
	var view MarkdownView
	for _, check := range []struct{ width, cells int }{{2, 2}, {4, 4}, {0, 4}, {-1, 4}, {17, 16}, {int(^uint(0) >> 1), 16}} {
		width := check.width
		style := MarkdownStyle{Size: 12, TabWidth: width}
		view.LayoutAppend(canvas, style, &document, 300)
		view.Paint(canvas, MarkdownPaint{})
		piece := &view.pieces[0]
		cells := check.cells
		if piece.text != "a"+strings.Repeat(" ", cells-1)+"b" || view.PlainText() != "a\tb" {
			t.Fatalf("tab=%d display=%q source=%q", width, piece.text, view.PlainText())
		}
		start, end := view.codeDisplayRange(piece, 1, 2)
		if start != 1 || end != cells {
			t.Fatalf("tab=%d selection display=%d..%d", width, start, end)
		}
		caret, ok := view.CaretAt(2)
		if !ok || abs32(caret.X-(piece.x+float32(cells)*piece.cell)) > 0.01 {
			t.Fatalf("tab=%d caret=%+v", width, caret)
		}
		if offset, ok := view.OffsetAt(gfx.Point{X: caret.X, Y: caret.Y + 1}); !ok || offset != 2 {
			t.Fatalf("tab=%d hit=%d %v", width, offset, ok)
		}
	}
}
