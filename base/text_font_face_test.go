package base

import (
	"strings"
	"testing"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// faceTestEngine scales proportional text by 1 + int(style.Face) when Face != 0,
// so each FontFace gets a distinct width, caret, selection, and hit geometry.
type faceTestEngine struct{}

func (engine *faceTestEngine) scale(face gfx.FontFace) float32 {
	return float32(1 + int(face))
}

func (engine *faceTestEngine) Width(value string, size, weight float32) float32 {
	return float32(utf8.RuneCountInString(value)) * size
}

func (engine *faceTestEngine) Caret(value string, size, weight float32, offset int) float32 {
	return float32(utf8.RuneCountInString(value[:offset])) * size
}

func (engine *faceTestEngine) Selection(dst []gfx.TextSpan, value string, size, weight float32, start, end int) []gfx.TextSpan {
	x := engine.Caret(value, size, weight, start)
	w := engine.Caret(value, size, weight, end) - x
	return append(dst, gfx.TextSpan{X: x, Width: w})
}

func (engine *faceTestEngine) OffsetAt(value string, size, weight, x float32) int {
	n := int(x/size + 0.5)
	if n <= 0 {
		return 0
	}
	count := 0
	for i := range value {
		if count == n {
			return i
		}
		count++
	}
	return len(value)
}

func (engine *faceTestEngine) WidthFace(value string, style gfx.TextStyle) float32 {
	return engine.Width(value, style.Size*engine.scale(style.Face), style.Weight)
}

func (engine *faceTestEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	return engine.Caret(value, style.Size*engine.scale(style.Face), style.Weight, offset)
}

func (engine *faceTestEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	return engine.Selection(dst, value, style.Size*engine.scale(style.Face), style.Weight, start, end)
}

func (engine *faceTestEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	offset := engine.OffsetAt(value, style.Size*engine.scale(style.Face), style.Weight, x)
	return gfx.TextHit{Offset: offset, X: engine.CaretFace(value, style, offset)}
}

func (engine *faceTestEngine) MonoCell(size float32, face gfx.MonoFace) gfx.MonoCellMetrics {
	return gfx.MonoCellMetrics{Advance: size / 2, Ascent: size, Descent: size * 0.2}
}

func faceTestCanvas() *gfx.Canvas {
	canvas := &gfx.Canvas{}
	canvas.SetTree(&tree)
	canvas.SetTextEngine(&faceTestEngine{})
	return canvas
}

func TestNodeSizeUnchangedWithFontFace(t *testing.T) {
	if unsafe.Sizeof(Node{}.FontFace) != 2 {
		t.Fatalf("Node.FontFace size = %d, want 2 (uint16, pointer-free)", unsafe.Sizeof(Node{}.FontFace))
	}
	if gap := unsafe.Offsetof(Node{}.Color) - unsafe.Offsetof(Node{}.Face); gap != 8 {
		t.Fatalf("Color - Face offset = %d, want 8 (fits in existing padding)", gap)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(Node{}) != 384 {
		t.Fatalf("Node size on 64-bit = %d, want 384", unsafe.Sizeof(Node{}))
	}
}

func TestBoxFontFacePropagatesToLabelWrapMeasureAndSelection(t *testing.T) {
	const size = 10
	face := gfx.FontFace(1) // 2x wider than interface font
	canvas := faceTestCanvas()
	var view View
	var single, wrapped, para, struck Box
	const prose = "alpha beta gamma delta epsilon zeta"

	canvas.Reset()
	view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 160, Height: 600}, func(f *Frame) {
		f.Column().Children(func() {
			f.Row().Children(func() {
				single = f.Text("ab").FontSize(size).FontFace(face)
			})
			wrapped = f.Wrap(prose).FontSize(size).FontFace(face)
			para = f.Paragraph(prose, 2).FontSize(size).FontFace(face)
			struck = f.Text("struck").FontSize(size).FontFace(face).Color(gfx.Color{Red: 1, Alpha: 1}).Strike()
		})
	})

	// Single-line measurement uses FaceTextEngine.WidthFace (2 chars * 10 * 2 = 40).
	if got := single.Rect().Width; got != 40 {
		t.Fatalf("single-line FontFace width = %v, want 40", got)
	}
	if got := single.N().FontFace; got != face {
		t.Fatalf("Node.FontFace = %v, want %v", got, face)
	}
	if wrapped.Rect().Height <= 17 || para.Rect().Height != 2*17 {
		t.Fatalf("wrapped height = %v, para height = %v", wrapped.Rect().Height, para.Rect().Height)
	}
	if struck.N().Natural != 120 {
		t.Fatalf("struck natural width = %v, want 120 (6 chars * 10 * 2)", struck.N().Natural)
	}

	style := gfx.TextStyle{Size: size, Face: face}
	for _, label := range canvas.Texts() {
		if label.Style.Face != face {
			t.Fatalf("painted %q with Face=%v, want %v", label.Value, label.Style.Face, face)
		}
		if label.Style.Mono {
			t.Fatalf("painted %q with Mono=true, want proportional", label.Value)
		}
		if w := canvas.TextWidthStyle(label.Value, style); w > 160 {
			t.Fatalf("line %q width %v exceeds 160 in FontFace %v", label.Value, w, face)
		}
	}

	// Strike rectangle uses TextWidthStyle with Face (120, not 60).
	rects := canvas.Rectangles()
	if len(rects) != 1 || rects[0].Bounds.Width != 120 {
		t.Fatalf("strike rect = %+v, want width 120", rects)
	}

	// Selection inside TextSelectionArea uses FaceTextEngine.HitFace and SelectionFace.
	theme := gfx.LightTheme()
	var area TextSelectionState
	page := NewPage(PageConfig{Theme: &theme})
	drawSelectionPage := func() {
		canvas.Reset()
		page.Draw(canvas, gfx.Rect{Width: 160, Height: 100}, func() {
			TextSelectionArea(&area).FillWidth().Children(func() {
				Text("abcd").FontSize(size).FontFace(face)
			})
		})
	}
	drawSelectionPage()
	if len(canvas.Texts()) != 1 {
		t.Fatalf("selection page texts = %+v, want 1", canvas.Texts())
	}
	abcdBounds := canvas.Texts()[0].Bounds
	y := abcdBounds.Y + abcdBounds.Height/2
	var target gfx.ID
	for _, hit := range canvas.Hits() {
		if pointInRect(abcdBounds.X+20, y, hit.Bounds) {
			target = hit.ID
		}
	}
	page.Pointer(gfx.PointerEvent{Target: target, Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: abcdBounds.X + 20, Y: y})
	page.Pointer(gfx.PointerEvent{Target: target, Kind: gfx.PointerMove, Button: gfx.PointerButtonPrimary, X: abcdBounds.X + 60, Y: y, Captured: true})
	page.Pointer(gfx.PointerEvent{Target: target, Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: abcdBounds.X + 60, Y: y, Captured: true})
	drawSelectionPage()

	if got := area.Selection.In(0); got != (TextRange{Anchor: 1, Focus: 3}) {
		t.Fatalf("selection range = %+v, want {1 3} for 20..60px at 20px/char", got)
	}
	foundSelection := false
	for _, rect := range canvas.Rectangles() {
		if rect.Bounds.X == abcdBounds.X+20 && rect.Bounds.Width == 40 {
			foundSelection = true
			break
		}
	}
	if !foundSelection {
		t.Fatalf("selection highlight did not use Face metrics (x+20, w=40); rects=%+v", canvas.Rectangles())
	}
}

func TestWrapCacheInvalidatesOnFontFaceChange(t *testing.T) {
	const width, size = 200, 10
	const prose = "alpha beta gamma delta epsilon zeta eta theta"
	canvas := faceTestCanvas()
	var view View

	render := func(face gfx.FontFace) []string {
		canvas.Reset()
		view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: width, Height: 600}, func(f *Frame) {
			f.Column().Children(func() {
				f.Wrap(prose).FontSize(size).FontFace(face)
			})
		})
		lines := make([]string, 0, len(canvas.Texts()))
		for _, text := range canvas.Texts() {
			if text.Style.Face != face {
				t.Fatalf("painted %q with Face=%v, want %v", text.Value, text.Style.Face, face)
			}
			if got := canvas.TextWidthStyle(text.Value, gfx.TextStyle{Size: size, Face: face}); got > width {
				t.Fatalf("line %q width %v > %v for face %v", text.Value, got, width, face)
			}
			lines = append(lines, text.Value)
		}
		return lines
	}

	lines0 := render(0)
	lines1 := render(1)
	lines2 := render(2)
	lines0Again := render(0)

	if !(len(lines0) < len(lines1) && len(lines1) < len(lines2)) {
		t.Fatalf("line counts did not increase with wider faces: face0=%d face1=%d face2=%d", len(lines0), len(lines1), len(lines2))
	}
	if strings.Join(lines0Again, "|") != strings.Join(lines0, "|") {
		t.Fatalf("face 0 after invalidation = %q, want %q", lines0Again, lines0)
	}
}

func TestMonoAndFontFacePrecedence(t *testing.T) {
	const size = 10
	propFace := gfx.FontFace(2)
	canvas := faceTestCanvas()
	var view View
	var monoThenFace, faceThenMono, monoFaceThenProp Box

	render := func(secondProp gfx.FontFace) {
		canvas.Reset()
		view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 400}, func(f *Frame) {
			f.Column().Children(func() {
				f.Row().Children(func() {
					monoThenFace = f.Text("ab").FontSize(size).Mono().FontFace(propFace)
					faceThenMono = f.Text("ab").FontSize(size).FontFace(propFace).Mono()
					monoFaceThenProp = f.Text("ab").FontSize(size).MonoFace(gfx.MonoClassic).FontFace(secondProp)
				})
				f.Wrap("abcdef ghijkl").FontSize(size).FontFace(secondProp).MonoFace(gfx.MonoClassic)
			})
		})
	}
	render(propFace)

	// Mono cell width is size/2 = 5, so 2 chars = 10px regardless of FontFace.
	for name, box := range map[string]Box{
		"Mono().FontFace()":     monoThenFace,
		"FontFace().Mono()":     faceThenMono,
		"MonoFace().FontFace()": monoFaceThenProp,
	} {
		if got := box.Rect().Width; got != 10 {
			t.Fatalf("%s width = %v, want 10 (Mono cell width)", name, got)
		}
	}
	for _, label := range canvas.Texts() {
		if !label.Style.Mono {
			t.Fatalf("label %q has Mono=false, want true", label.Value)
		}
		if label.Style.Face != 0 {
			t.Fatalf("label %q has proportional Face=%v, want 0 when Mono is active", label.Value, label.Style.Face)
		}
	}
	if got := canvas.Texts()[2].Style.MonoFace; got != gfx.MonoClassic {
		t.Fatalf("MonoFace = %v, want MonoClassic", got)
	}

	// Changing FontFace while Mono is active must not leak into painted Style.Face.
	render(gfx.FontFace(3))
	for _, label := range canvas.Texts() {
		if !label.Style.Mono || label.Style.Face != 0 {
			t.Fatalf("after FontFace change, label %q got Style=%+v", label.Value, label.Style)
		}
	}
}

func TestFontFaceTextAllocatesNothingOnceWarm(t *testing.T) {
	face := gfx.FontFace(1)
	canvas := faceTestCanvas()
	theme := gfx.LightTheme()
	var view View
	run := func() {
		canvas.Reset()
		view.Draw(canvas, theme, gfx.Rect{Width: 160, Height: 300}, func(f *Frame) {
			f.Column().Fill().Pad(4).Gap(4).Children(func() {
				f.Text("single line").FontSize(10).FontFace(face)
				f.Wrap("一段很长很长的中文，需要不止两行才能放下，所以会被截断。").FontSize(10).FontFace(face)
				f.Paragraph("see /usr/local/share/applications/firefox.desktop and more text", 2).FontSize(10).FontFace(face)
				f.Text("a file name that is far too long to fit.tar.gz").FontSize(10).FontFace(face).Ellipsis()
			})
		})
	}
	run()
	if allocs := testing.AllocsPerRun(200, run); allocs != 0 {
		t.Fatalf("warm FontFace text page allocates %v times per frame, want 0", allocs)
	}
}

func BenchmarkWrappedFontFaceParagraphs(b *testing.B) {
	face := gfx.FontFace(1)
	canvas := faceTestCanvas()
	theme := gfx.LightTheme()
	var view View
	b.ReportAllocs()
	for b.Loop() {
		canvas.Reset()
		view.Draw(canvas, theme, gfx.Rect{Width: 160, Height: 600}, func(f *Frame) {
			f.Column().Fill().Gap(4).Children(func() {
				for range 20 {
					f.Wrap("连接服务器失败，请检查网络后重试。see /var/log/system/very-long-name.log").FontSize(10).FontFace(face)
				}
			})
		})
	}
}

type changingFaceEngine struct {
	faceTestEngine
	gen uint32
}

func (e *changingFaceEngine) FontGeneration() uint32 { return e.gen }
func (e *changingFaceEngine) WidthFace(s string, style gfx.TextStyle) float32 {
	return float32(len(s)) * style.Size * float32(e.gen)
}
func TestWrapCacheInvalidatesOnFontGeneration(t *testing.T) {
	c := faceTestCanvas()
	e := &changingFaceEngine{gen: 1}
	c.SetTextEngine(e)
	render := func(v *View) int {
		c.Reset()
		v.Draw(c, gfx.LightTheme(), gfx.Rect{Width: 200, Height: 600}, func(f *Frame) {
			f.Column().Children(func() { f.Wrap("alpha beta gamma delta epsilon zeta eta theta").FontSize(10).FontFace(1) })
		})
		return len(c.Texts())
	}
	var v View
	original := render(&v)
	e.gen = 2
	if c.FontGeneration() != 2 {
		t.Fatal("generation unchanged")
	}
	reused, fresh := render(&v), render(&View{})
	if original == fresh {
		t.Fatal("invalid fixture")
	}
	if reused != fresh {
		t.Fatalf("first=%d reused=%d fresh=%d", original, reused, fresh)
	}
}

func (e *changingFaceEngine) SetFontFamily(string) {}
