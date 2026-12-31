package framebuild

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func opaqueBitmap(id uint64, version uint32, width, height int) gfx.Bitmap {
	pixels := make([]byte, width*height*4)
	for index := 3; index < len(pixels); index += 4 {
		pixels[index] = 255
	}
	return gfx.Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4, ID: id, Version: version}
}

func TestBackdropWithoutTextOrOtherImages(t *testing.T) {
	var canvas gfx.Canvas
	bounds := gfx.Rect{Width: 4, Height: 4}
	canvas.DrawBackdrop(opaqueBitmap(7, 1, 4, 4), bounds, bounds)
	frame, err := New(&canvas).Build()
	if err != nil || len(frame.TextLabels) != 1 || frame.TextLabels[0].BitmapID != 7 {
		t.Fatalf("backdrop-only frame: labels=%+v err=%v", frame.TextLabels, err)
	}
}

func platformColor(color gfx.Color) platform.Color {
	return platform.Color{
		Red: float64(color.Red), Green: float64(color.Green),
		Blue: float64(color.Blue), Alpha: float64(color.Alpha),
	}
}

// TestBuilderCharacterizesTheFrame paints a deterministic scene and checks the
// frame the builder reconciles: shape geometry, colors and order, the clips and
// layers stamped onto them, and every field of the labels that carry text and
// bitmaps to the platform.
func TestBuilderCharacterizesTheFrame(t *testing.T) {
	sharp := gfx.Color{Red: 1, Alpha: 1}
	round := gfx.Color{Green: 1, Alpha: 1}
	shade := gfx.Color{Blue: 1, Alpha: 0.5}
	cut := gfx.Color{Red: 0.2, Green: 0.4, Blue: 0.6, Alpha: 1}
	layered := gfx.Color{Red: 0.9, Green: 0.8, Alpha: 1}
	quadTint := [4]gfx.Color{
		{Red: 1, Alpha: 1}, {Green: 1, Alpha: 1},
		{Blue: 1, Alpha: 1}, {Red: 1, Green: 1, Alpha: 1},
	}
	textColor := gfx.Color{Red: 0.5, Green: 0.5, Blue: 0.5, Alpha: 1}

	backdrop := opaqueBitmap(7, 1, 4, 4)
	picture := opaqueBitmap(9, 3, 8, 4)
	clip := gfx.Rect{X: 40, Y: 40, Width: 60, Height: 60}
	sharpBounds := gfx.Rect{Width: 30, Height: 30}
	roundBounds := gfx.Rect{X: 10, Y: 10, Width: 20, Height: 20}
	shadowBounds := gfx.Rect{X: 15, Y: 15, Width: 20, Height: 20}
	cutBounds := gfx.Rect{X: 50, Y: 50, Width: 100, Height: 100}
	layerBounds := gfx.Rect{X: 60, Y: 10, Width: 10, Height: 10}
	imageBounds := gfx.Rect{X: 70, Y: 10, Width: 16, Height: 8}
	proportional := gfx.Rect{X: 4, Y: 4, Width: 60, Height: 14}
	runsBounds := gfx.Rect{X: 4, Y: 100, Width: 56, Height: 12}
	layerText := gfx.Rect{X: 4, Y: 120, Width: 60, Height: 14}
	warpBounds := gfx.Rect{X: 4, Y: 140, Width: 60, Height: 14}
	warpQuad := gfx.Quad{
		Points: [4]gfx.Point{{X: 4, Y: 140}, {X: 64, Y: 144}, {X: 6, Y: 154}, {X: 62, Y: 156}},
		Tint:   quadTint,
	}
	runs := []gfx.TextRun{
		{Column: 0, Bytes: 1, Cells: 1, Color: textColor, Underline: true},
		{Column: 1, Bytes: 1, Cells: 1, Color: textColor, Strike: true},
	}

	var canvas gfx.Canvas
	canvas.DrawBackdrop(backdrop, gfx.Rect{X: 0, Y: 0, Width: 4, Height: 4}, gfx.Rect{X: 0, Y: 0, Width: 20, Height: 20})
	canvas.Fill(sharpBounds, sharp)
	canvas.Rounded(roundBounds, 8, round)
	canvas.Shadow(shadowBounds, 4, gfx.ShadowStyle{OffsetY: 2, Blur: 6}, shade)
	face := gfx.FontFamily("Frame Test Prose")
	canvas.Label("proportional", proportional, gfx.TextStyle{Size: 12, Weight: 400, Face: face, Color: textColor})
	canvas.Clip(clip)
	canvas.Fill(cutBounds, cut)
	canvas.Label("cut label", gfx.Rect{X: 30, Y: 40, Width: 60, Height: 12}, gfx.TextStyle{Size: 12, Color: textColor})
	canvas.FillQuad(gfx.Quad{
		Points: [4]gfx.Point{{X: 30, Y: 30}, {X: 70, Y: 30}, {X: 30, Y: 70}, {X: 70, Y: 70}},
		Tint:   quadTint,
	})
	canvas.Unclip()
	canvas.LabelRuns("ab", runsBounds, gfx.TextStyle{Size: 10, Mono: true, Color: textColor}, 7, runs)
	canvas.PushLayer(5)
	canvas.Fill(layerBounds, layered)
	canvas.DrawBitmapShaded(picture, gfx.Rect{Width: 8, Height: 4}, imageBounds, 3, 0.25)
	canvas.Label("layered", layerText, gfx.TextStyle{Size: 12, Color: textColor})
	canvas.PopLayer()
	canvas.LabelQuad("warped", warpBounds, warpQuad, gfx.TextStyle{Size: 12, Color: textColor})

	canvasTriangles := append([]gfx.Triangle(nil), canvas.Triangles()...)
	if len(canvasTriangles) != 2 {
		t.Fatalf("canvas painted %d triangles, want 2", len(canvasTriangles))
	}

	builder := New(&canvas)
	frame, err := builder.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Shapes: the backdrop shifts every canvas layer one up, taking platform
	// layer zero; the topmost layer stays topmost.
	instances := frame.Rectangles
	wantKinds := []scene.Kind{
		scene.KindRectangle, scene.KindRectangle, scene.KindShadow,
		scene.KindRectangle, scene.KindTriangle, scene.KindTriangle, scene.KindRectangle,
	}
	if len(instances) != len(wantKinds) {
		t.Fatalf("built %d instances, want %d: %+v", len(instances), len(wantKinds), instances)
	}
	for index, want := range wantKinds {
		if instances[index].Kind != want {
			t.Fatalf("instance %d kind = %d, want %d: %+v", index, instances[index].Kind, want, instances)
		}
	}
	if got := instances[0]; got.Bounds != scene.Rect(sharpBounds) || got.Color != scene.Color(sharp) || got.Radius != 0 {
		t.Errorf("sharp rectangle = %+v", got)
	}
	if got := instances[1]; got.Bounds != scene.Rect(roundBounds) || got.Color != scene.Color(round) || got.Radius != 8 {
		t.Errorf("rounded rectangle = %+v", got)
	}
	if got := instances[2]; got.Bounds != scene.Rect(shadowBounds) || got.Color != scene.Color(shade) ||
		got.Radius != 4 || got.Shadow != (scene.Shadow{OffsetY: 2, Blur: 6}) {
		t.Errorf("shadow = %+v", got)
	}
	if got := instances[3]; got.Bounds != scene.Rect(cutBounds) || !got.Clipped || got.Clip != scene.Rect(clip) {
		t.Errorf("clipped rectangle = %+v, want its full bounds and the clip", got)
	}
	for index := range canvasTriangles {
		got := instances[4+index]
		want := SceneTriangle(canvasTriangles[index])
		if got.Points != want.Points || got.Color != want.Color || got.EdgeMask != want.EdgeMask {
			t.Errorf("triangle %d = %+v, want %+v", index, got, want)
		}
		if got.EdgeMask == 0 || !got.Shade.On {
			t.Errorf("triangle %d lost its edge mask or shading: %+v", index, got)
		}
		if !got.Clipped || got.Clip != scene.Rect(clip) {
			t.Errorf("triangle %d did not keep its clip: %+v", index, got)
		}
	}
	if got := instances[6]; got.Bounds != scene.Rect(layerBounds) || got.Color != scene.Color(layered) || got.Layer != 6 {
		t.Errorf("layered rectangle = %+v, want platform layer 6", got)
	}
	for index, instance := range instances[:6] {
		if instance.Layer != 1 {
			t.Errorf("instance %d layer = %d, want 1 above the backdrop", index, instance.Layer)
		}
	}

	// Labels: the backdrop first, then images and text merged by paint order.
	labels := builder.Labels()
	if len(labels) != 7 {
		t.Fatalf("labels = %d, want 7: %+v", len(labels), labels)
	}
	if got := labels[0]; got.BitmapID != backdrop.ID || !got.BitmapUpload || got.Layer != 0 || got.ShapesBefore != 0 ||
		got.BitmapWidth != 4 || got.BitmapHeight != 4 || got.BitmapStride != 16 {
		t.Errorf("backdrop label = %+v", got)
	}
	if got := labels[1]; got.Value != "proportional" || got.Layer != 1 || got.ShapesBefore != 3 ||
		got.FontSize != 12 || got.Weight != 400 || got.Face != face || got.Color != platformColor(textColor) || got.Mono {
		t.Errorf("proportional label = %+v", got)
	}
	if got := labels[2]; got.Value != "cut label" || got.Layer != 1 || got.ShapesBefore != 4 ||
		!got.Clipped || got.Clip != clip {
		t.Errorf("clipped label = %+v, want its clip and the shapes before it", got)
	}
	if got := labels[3]; got.Value != "ab" || !got.Mono || got.CellWidth != 7 || got.Layer != 1 || got.ShapesBefore != 6 {
		t.Errorf("runs label = %+v", got)
	} else if len(got.Runs) != 2 || !got.Runs[0].Underline || !got.Runs[1].Strike {
		t.Errorf("runs label lost its decorations: %+v", got.Runs)
	}
	if got := labels[4]; got.BitmapID != picture.ID || got.BitmapVersion != picture.Version || got.Layer != 6 ||
		got.ShapesBefore != 7 || got.BitmapWidth != 8 || got.BitmapHeight != 4 || !got.BitmapUpload ||
		got.ImageRadius != 3 || got.ImageFade != 0.25 {
		t.Errorf("image label = %+v", got)
	}
	if got := labels[5]; got.Value != "layered" || got.Layer != 6 || got.ShapesBefore != 7 {
		t.Errorf("layered label = %+v", got)
	}
	if got := labels[6]; got.Value != "warped" || !got.HasQuad || got.Quad != warpQuad.Points || got.Layer != 1 || got.ShapesBefore != 7 {
		t.Errorf("warped label = %+v", got)
	} else {
		for corner, tint := range warpQuad.Tint {
			if got.Tint[corner] != platformColor(tint) {
				t.Errorf("warped tint %d = %+v, want %+v", corner, got.Tint[corner], platformColor(tint))
			}
		}
	}

	// An unchanged repaint sends no labels, but still describes every instance.
	again, err := builder.Build()
	if err != nil {
		t.Fatalf("unchanged Build: %v", err)
	}
	if again.TextLabels != nil {
		t.Fatalf("unchanged repaint sent labels: %+v", again.TextLabels)
	}
	if !again.Update.Empty() {
		t.Fatalf("unchanged repaint produced renderer work: %+v", again.Update)
	}
	if len(again.Rectangles) != len(wantKinds) {
		t.Fatalf("unchanged repaint returned %d instances, want %d", len(again.Rectangles), len(wantKinds))
	}
	if !reflect.DeepEqual(again.Rectangles, frame.Rectangles) {
		t.Fatalf("unchanged repaint changed the instances")
	}
}

// TestBuilderRestagesOnlyChangedBitmaps checks that a changed tile carries its
// pixels again while an unchanged frame does not.
func TestBuilderRestagesOnlyChangedBitmaps(t *testing.T) {
	bitmap := opaqueBitmap(11, 1, 4, 4)
	tile := gfx.Rect{X: 4, Y: 4, Width: 8, Height: 8}
	paint := func(canvas *gfx.Canvas) {
		canvas.DrawBitmap(bitmap, tile)
	}
	uploads := func(labels []platform.TextLabel) (count int) {
		for _, label := range labels {
			if label.BitmapUpload {
				count++
			}
		}
		return count
	}

	var canvas gfx.Canvas
	paint(&canvas)
	builder := New(&canvas)
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := uploads(builder.Labels()); got != 1 {
		t.Fatalf("first frame uploaded %d bitmaps, want 1", got)
	}

	if frame, err := builder.Build(); err != nil {
		t.Fatalf("unchanged Build: %v", err)
	} else if frame.TextLabels != nil {
		t.Fatalf("unchanged frame sent labels: %+v", frame.TextLabels)
	}

	bitmap.Version++
	canvas.Reset()
	paint(&canvas)
	frame, err := builder.Build()
	if err != nil {
		t.Fatalf("changed Build: %v", err)
	}
	if frame.TextLabels == nil || len(frame.TextLabels) != 1 {
		t.Fatalf("changed bitmap sent no labels: %+v", frame.TextLabels)
	}
	if !frame.TextLabels[0].BitmapUpload || frame.TextLabels[0].BitmapVersion != 2 {
		t.Fatalf("changed bitmap label = %+v, want its pixels and version 2", frame.TextLabels[0])
	}
}

func TestBuilderCarriesBitmapQuadsAsUploadedAxisAlignedPixels(t *testing.T) {
	bitmap := opaqueBitmap(12, 1, 2, 4)
	white := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	quad := gfx.Quad{
		Points: [4]gfx.Point{{X: 4, Y: 1}, {X: 4, Y: 3}, {Y: 1}, {Y: 3}},
		Tint:   [4]gfx.Color{white, white, white, white},
	}
	var canvas gfx.Canvas
	canvas.SetPixelScale(1)
	canvas.DrawBitmapQuad(bitmap, gfx.Rect{Width: 2, Height: 4}, quad, 0)

	builder := New(&canvas)
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	labels := builder.Labels()
	if len(labels) != 1 {
		t.Fatalf("label count = %d, want 1", len(labels))
	}
	label := labels[0]
	if label.X != 0 || label.Y != 1 || label.Width != 4 || label.Height != 2 {
		t.Fatalf("warped image bounds = (%v, %v, %v, %v), want (0, 1, 4, 2)", label.X, label.Y, label.Width, label.Height)
	}
	if label.HasQuad || label.BitmapID != 0 || !label.BitmapUpload ||
		label.BitmapWidth != 4 || label.BitmapHeight != 2 {
		t.Fatalf("warped image label = %+v, want uploaded axis-aligned pixels", label)
	}
}

// The memo hands a line that arrives unchanged back as it replaced it, and a
// line whose runs changed — a recolour keeps the value — gets a replacement
// built for the new runs, not the remembered one.
func TestReplaceCellGlyphsMemoFollowsItsInput(t *testing.T) {
	builder := New(&gfx.Canvas{})
	value := "┌──┐ ok"
	runs := []gfx.TextRun{{Bytes: int32(len(value)), Cells: 6, Color: gfx.Color{Alpha: 1}}}
	firstValue, firstRuns := builder.replaceCellGlyphs(value, runs)
	if firstValue == value {
		t.Fatalf("a line with cell glyphs came back unchanged: %q", firstValue)
	}
	againValue, againRuns := builder.replaceCellGlyphs(value, runs)
	if againValue != firstValue || &againRuns[0] != &firstRuns[0] {
		t.Fatal("the same line was replaced again instead of remembered")
	}

	recolored := []gfx.TextRun{{Bytes: int32(len(value)), Cells: 6, Color: gfx.Color{Red: 1, Alpha: 1}}}
	recValue, recRuns := builder.replaceCellGlyphs(value, recolored)
	if recRuns[0].Color != recolored[0].Color {
		t.Fatalf("a recoloured line got the remembered colour %+v", recRuns[0].Color)
	}
	if recValue != firstValue {
		t.Fatalf("the replacement text changed with the colour: %q and %q", recValue, firstValue)
	}

	plain := "plain line"
	plainRuns := []gfx.TextRun{{Bytes: int32(len(plain)), Cells: 10, Color: gfx.Color{Alpha: 1}}}
	outValue, outRuns := builder.replaceCellGlyphs(plain, plainRuns)
	if outValue != plain || &outRuns[0] != &plainRuns[0] {
		t.Fatal("a line without cell glyphs was copied or remembered")
	}
}

// A scrolled list whose rows each clip themselves changes only where the clips
// cut: the frame sends the instances whose clip moved, not the whole page, and
// when a row leaves while the clips move the update still ends at the new total.
func TestBuilderSendsOnlyTheInstancesWhoseClipMoved(t *testing.T) {
	const page, rows = 50, 6
	scroll, clipTop, shown := float32(0), float32(2), rows
	paint := func(canvas *gfx.Canvas) {
		for index := range page {
			canvas.Fill(gfx.Rect{X: float32(index), Width: 1, Height: 1}, gfx.Color{Alpha: 1})
		}
		for index := range shown {
			top := float32(index*10) - scroll
			canvas.Clip(gfx.Rect{Y: clipTop, Width: 100, Height: 50})
			canvas.Fill(gfx.Rect{Y: top, Width: 100, Height: 10}, gfx.Color{Red: 1, Alpha: 1})
			canvas.Unclip()
		}
	}
	var canvas gfx.Canvas
	paint(&canvas)
	builder := New(&canvas)
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	covers := func(update render.Update, index int) bool {
		return update.Rebuild || index >= update.First && index < update.First+update.Count
	}

	scroll = 1
	canvas.Reset()
	paint(&canvas)
	frame, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	if frame.Update.Rebuild || frame.Update.First < page {
		t.Fatalf("scrolling the clipped rows sent %+v, want only the rows after the %d still shapes", frame.Update, page)
	}
	for index := page; index < page+rows; index++ {
		if !covers(frame.Update, index) {
			t.Fatalf("row %d moved but the update %+v leaves it behind", index, frame.Update)
		}
	}

	clipTop, shown = 3, rows-1
	canvas.Reset()
	paint(&canvas)
	if frame, err = builder.Build(); err != nil {
		t.Fatal(err)
	}
	total := len(frame.Rectangles)
	if total != page+rows-1 || frame.Update.Rebuild || !frame.Update.Shrink || frame.Update.First+frame.Update.Count != total || !covers(frame.Update, page) {
		t.Fatalf("a row left while the clips moved: total %d, update %+v, want a shrinking range from row %d to the total", total, frame.Update, page)
	}
}

// A terminal that scrolls shows a new line each frame while the rest of its
// screen stays. Those rows keep their replacements however many lines have
// gone past: a memo that empties when full rebuilds the whole screen each time
// the history reaches its limit.
func TestReplaceCellGlyphsMemoKeepsTheScreenWhileLinesStreamPast(t *testing.T) {
	builder := New(&gfx.Canvas{})
	line := func(number int) (string, []gfx.TextRun) {
		value := fmt.Sprintf("│ %6d │", number)
		return value, []gfx.TextRun{{Bytes: int32(len(value)), Cells: 10, Color: gfx.Color{Alpha: 1}}}
	}
	const screen = 40
	built := map[int]*gfx.TextRun{}
	for frame := range 4 * cellReplaceLimit {
		for number := frame; number < frame+screen; number++ {
			value, runs := line(number)
			_, out := builder.replaceCellGlyphs(value, runs)
			if earlier, ok := built[number]; ok && earlier != &out[0] {
				t.Fatalf("frame %d rebuilt line %d, which stayed on screen", frame, number)
			}
			built[number] = &out[0]
		}
	}
}

// BenchmarkReplaceCellGlyphsSteady is a bordered grid page resent after one
// keystroke: every row's line is one the memo already holds.
func BenchmarkReplaceCellGlyphsSteady(b *testing.B) {
	builder := New(&gfx.Canvas{})
	const rows = 120
	values := make([]string, rows)
	runs := make([][]gfx.TextRun, rows)
	for row := range rows {
		values[row] = fmt.Sprintf("│ %-20s │ %8d │ %-30s │", "host", row, "connected")
		runs[row] = []gfx.TextRun{{Bytes: int32(len(values[row])), Cells: 70, Color: gfx.Color{Alpha: 1}}}
		builder.replaceCellGlyphs(values[row], runs[row])
	}
	b.ReportAllocs()
	for b.Loop() {
		for row := range rows {
			builder.replaceCellGlyphs(values[row], runs[row])
		}
	}
}

func TestPlainLabelUpdatesMatchFreshFrame(t *testing.T) {
	var c gfx.Canvas
	builder := New(&c)
	for _, n := range []int{5, 5, 5, 4, 6, 6} {
		c.Reset()
		for i := range n {
			label := fmt.Sprint(i)
			if i == 2 {
				label = fmt.Sprint(n, len(builder.Labels()))
			}
			c.Label(label, gfx.Rect{X: float32(i) * 30, Y: 1, Width: 30, Height: 20}, gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}})
		}
		got, err := builder.Build()
		if err != nil {
			t.Fatal(err)
		}
		want, err := New(&c).Build()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(builder.Labels(), want.TextLabels) {
			t.Fatal("retained labels differ from cold build")
		}
		if got.TextLabels != nil && !reflect.DeepEqual(got.TextLabels, want.TextLabels) {
			t.Fatal("incomplete label payload")
		}
		if frame, err := builder.Build(); err != nil || frame.TextLabels != nil {
			t.Fatal("redundant update", err)
		}
	}
}

func BenchmarkLabelPatch(b *testing.B) {
	for _, n := range []int{400, 4000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			var c gfx.Canvas
			for i := range n {
				c.Label("label", gfx.Rect{Y: float32(i) * 16, Width: 80, Height: 16}, gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}})
			}
			builder := New(&c)
			if _, err := builder.Build(); err != nil {
				b.Fatal(err)
			}
			labels := c.Texts()
			values := [2]string{"odd", "even"}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				labels[n/2].Value = values[i%2]
				frame, err := builder.Build()
				if err != nil || len(frame.TextLabels) != n {
					b.Fatal("incomplete update", err)
				}
			}
		})
	}
}

func BenchmarkMixedLabelPatch(b *testing.B) {
	for _, n := range []int{40, 400, 4000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			var c gfx.Canvas
			tile := opaqueBitmap(4, 1, 4, 4)
			for i := range n {
				r := gfx.Rect{Y: float32(i) * 16, Width: 80, Height: 16}
				if i%20 == 0 {
					c.DrawBitmap(tile, r)
				}
				if i%2 == 0 {
					c.LabelRuns("row", r, gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}}, 7, []gfx.TextRun{{Bytes: 3, Cells: 3, Color: gfx.Color{Alpha: 1}}})
				} else {
					c.Label("item", r, gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}})
				}
			}
			builder := New(&c)
			if _, err := builder.Build(); err != nil {
				b.Fatal(err)
			}
			runs := c.AllTextRuns()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				runs[n/4].Italic = i%2 == 0
				if frame, err := builder.Build(); err != nil || len(frame.TextLabels) != n+n/20 {
					b.Fatal("missing labels", err)
				}
			}
		})
	}
}

func TestMixedLabelPatchesMatchFullBuild(t *testing.T) {
	var c gfx.Canvas
	builder := New(&c)
	tile := opaqueBitmap(42, 1, 4, 4)
	r := gfx.Rect{X: 4.25, Width: 70, Height: 16}
	style := gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}}
	for step := range 80 {
		c.Reset()
		// A clipped-out row moves the canvas run offsets independently of
		// the retained labels. Neither reset nor a later patch may expose it.
		if step%2 == 0 {
			c.Clip(gfx.Rect{X: 1000, Width: 1, Height: 1})
			c.LabelRuns("x", r, style, 7, []gfx.TextRun{{Bytes: 1, Cells: 1, Column: 99}})
			c.Unclip()
		}
		text := "ab"
		if step%5 == 0 {
			text = "│b"
		}
		runs := []gfx.TextRun{{Bytes: int32(len(text)), Cells: 2, Italic: step%3 == 0, Color: style.Color}}
		if step%7 == 0 {
			runs = []gfx.TextRun{{Bytes: int32(len(text) - 1), Cells: 1, Color: style.Color}, {Bytes: 1, Cells: 1, Column: 1, Color: style.Color}}
		}
		c.LabelRuns(text, r, style, 7, runs)
		if step%11 == 0 {
			tile.Version++
		}
		if step%13 == 0 {
			c.DrawBitmap(tile, r)
		}
		c.Label(fmt.Sprint(step), r, style)
		if step%13 != 0 {
			c.DrawBitmap(tile, r)
		}
		c.LabelRuns("z", r, style, 7, []gfx.TextRun{{Bytes: 1, Cells: 1, Weight: 500, Color: style.Color}})
		frame, err := builder.Build()
		if err != nil {
			t.Fatal(err)
		}
		cold, err := New(&c).Build()
		if err != nil {
			t.Fatal(err)
		}
		if len(frame.TextLabels) != len(cold.TextLabels) {
			t.Fatalf("step %d: partial update", step)
		}
		for i, want := range cold.TextLabels {
			if want.BitmapID == tile.ID {
				want.BitmapUpload = step%11 == 0 || step%13 == 0 || step%13 == 1
			}
			if !reflect.DeepEqual(frame.TextLabels[i], want) {
				t.Fatalf("step %d label %d: got %+v want %+v", step, i, frame.TextLabels[i], want)
			}
		}
		if next, err := builder.Build(); err != nil || next.TextLabels != nil {
			t.Fatalf("step %d: spurious label update: %v", step, err)
		}
		builder.Trim()
	}
}

func TestPatchSeesRunOnlyChanges(t *testing.T) {
	var c gfx.Canvas
	terminalFrame(&c, 40, overhangRuns())
	builder := New(&c)
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	runs := c.TextRuns(c.Texts()[19])
	for i := range 200 {
		runs[0].Underline = !runs[0].Underline
		frame, err := builder.Build()
		if err != nil || len(frame.TextLabels) != 40 {
			t.Fatal("missing run-only update", err)
		}
		got := frame.TextLabels[19].Runs[0]
		if got.Underline != runs[0].Underline || got.Column != runs[0].Column+overhangCells || len(builder.labelRuns) != len(c.AllTextRuns()) {
			t.Fatalf("iteration %d: corrupted or accumulated grid runs", i)
		}
	}
}

func TestPlainPatchFallsBackAfterPartialChange(t *testing.T) {
	var c gfx.Canvas
	for i := range 4 {
		c.Label("old", gfx.Rect{Y: float32(i) * 20, Width: 100, Height: 18}, gfx.TextStyle{Size: 12})
	}
	b := New(&c)
	compare := func() {
		t.Helper()
		got, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		fresh := New(&c)
		want, err := fresh.Build()
		if err != nil || !reflect.DeepEqual(got.TextLabels, want.TextLabels) || !reflect.DeepEqual(b.ClippedTexts(), fresh.ClippedTexts()) {
			t.Fatalf("patch differs from full build: %v", err)
		}
		if again, err := b.Build(); err != nil || again.TextLabels != nil {
			t.Fatal("unchanged frame republished", err)
		}
	}
	compare()
	labels := c.Texts()
	labels[1].Value = "updated"
	labels[3].HasClip = true
	labels[3].ClipOf = gfx.Rect{Width: 1, Height: 1}
	compare()
	labels[3].HasClip = false
	compare()
	labels[0].Value = "first"
	labels[2].Bounds.Width = 0
	compare()
	labels[2].Bounds.Width = 100
	compare()
	labels[3].Layer = 5
	labels[1].Value = "last"
	compare()
}

func TestPlainSnapshotSurvivesStructuralChange(t *testing.T) {
	for _, kind := range []string{"shape", "image", "runs", "clipped"} {
		t.Run(kind, func(t *testing.T) {
			var c gfx.Canvas
			b := New(&c)
			r := gfx.Rect{Width: 80, Height: 20}
			style := gfx.TextStyle{Size: 12}
			for step := range 4 {
				c.Reset()
				c.Label(fmt.Sprint(step), r, style)
				if step == 2 {
					switch kind {
					case "shape":
						c.Rounded(r, 2, gfx.Color{Alpha: 1})
					case "image":
						c.DrawBitmap(opaqueBitmap(4, 1, 2, 2), r)
					case "clipped":
						c.Clip(gfx.Rect{X: 100, Width: 1, Height: 1})
					}
				}
				if step == 2 && kind == "runs" {
					c.LabelRuns("x", r, style, 7, []gfx.TextRun{{Bytes: 1, Cells: 1, Italic: true}})
				} else {
					c.Label("tail", r, style)
				}
				if step == 2 && kind == "clipped" {
					c.Unclip()
				}
				got, err := b.Build()
				if err != nil {
					t.Fatal(err)
				}
				if step == 0 {
					b.MarkInitialBitmapUploads()
				}
				fresh := New(&c)
				want, err := fresh.Build()
				if err != nil || !reflect.DeepEqual(got.TextLabels, want.TextLabels) || !reflect.DeepEqual(b.ClippedTexts(), fresh.ClippedTexts()) {
					t.Fatalf("step %d differs from fresh frame: %v", step, err)
				}
				b.Trim()
				if next, err := b.Build(); err != nil || next.TextLabels != nil {
					t.Fatalf("step %d republished: %v", step, err)
				}
			}
		})
	}
}

func TestClippedLabelRunsMatchFreshBuild(t *testing.T) {
	var c gfx.Canvas
	b := New(&c)
	r := gfx.Rect{Width: 96, Height: 18}
	for i := range 24 {
		c.Reset()
		c.Clip(gfx.Rect{Width: 90, Height: 60})
		style := gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}}
		c.Fill(r, style.Color)
		for j := range 5 {
			if j == 2 {
				c.Fill(r, style.Color)
			}
			rect := r
			rect.Y = float32(18 * j)
			if i%4 == 3 {
				rect.X = 4
			}
			if i%7 == 6 {
				style.Weight = 600
			}
			c.Label(fmt.Sprintf("%d-%d", i, j), rect, style)
		}
		c.Unclip()
		got, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := New(&c).Build()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.TextLabels, fresh.TextLabels) || !reflect.DeepEqual(got.Rectangles, fresh.Rectangles) {
			t.Fatalf("incremental build differs at step %d", i)
		}
		same, err := b.Build()
		if err != nil || same.TextLabels != nil {
			t.Fatalf("repeated frame at %d: %v", i, err)
		}
	}
}

func TestLabelPatchAfterVisibilityAndOrderChanges(t *testing.T) {
	var c gfx.Canvas
	b := New(&c)
	r := gfx.Rect{Width: 48, Height: 18}
	style := gfx.TextStyle{Size: 12, Color: gfx.Color{Alpha: 1}}
	for step := range 72 {
		c.Reset()
		if step%3 == 0 {
			c.Fill(r, style.Color)
		}
		c.Label(fmt.Sprint(step), r, style)
		if step%3 != 0 {
			c.Fill(r, style.Color)
		}
		if step%5 == 0 {
			c.Clip(gfx.Rect{Y: 100, Width: 10, Height: 10})
		}
		c.Label("last", r, style)
		if step%5 == 0 {
			c.Unclip()
		}
		if step%6 == 0 {
			c.LabelRuns("x", r, style, 7, []gfx.TextRun{{Bytes: 1, Cells: 1}})
		}
		if step%9 == 0 {
			c.DrawBitmap(opaqueBitmap(1, 1, 4, 4), r)
		}
		if step%11 == 0 {
			c.Reset()
		}
		got, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		fresh := New(&c)
		want, err := fresh.Build()
		if err != nil {
			t.Fatal(err)
		}
		if len(got.TextLabels) != len(want.TextLabels) || !reflect.DeepEqual(b.ClippedTexts(), fresh.ClippedTexts()) && len(b.ClippedTexts()) != 0 {
			t.Fatalf("visibility mismatch at %d", step)
		}
		for j := range want.TextLabels {
			if !reflect.DeepEqual(got.TextLabels[j], want.TextLabels[j]) {
				t.Fatalf("slot %d differs at step %d", j, step)
			}
		}
		if again, err := b.Build(); err != nil || again.TextLabels != nil {
			t.Fatalf("unstable step %d: %v", step, err)
		}
		b.Trim()
	}
}

func TestTransparentFacesPreserveGradientAndLabelOrder(t *testing.T) {
	var c gfx.Canvas
	b := New(&c)
	rect := gfx.Rect{Width: 90, Height: 36}
	white := gfx.RGB(255, 255, 255)
	for _, alpha := range []float32{1, 0, 0, 0.5, 1} {
		c.Reset()
		c.BeginFrame()
		face := gfx.Triangle{Points: [3]gfx.Point{{}, {X: 20}, {Y: 16}}, Color: white}
		c.AppendTriangle(face)
		c.Label("one", rect, gfx.TextStyle{Size: 12, Color: white})
		c.AppendTriangle(face)
		face.Shaded = true
		face.Shade[1] = white
		c.AppendTriangle(face)
		c.Label("two", rect, gfx.TextStyle{Size: 12, Color: white})
		c.EndFrame()
		// Opacity changes after tessellation when a presence fades.
		c.Triangles()[0].Color.Alpha = alpha
		c.Triangles()[1].Color.Alpha = alpha
		c.Triangles()[2].Color.Alpha = 0
		frame, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if alpha == 0 {
			want = 0
		}
		labels := b.Labels()
		if len(c.Triangles()) != 3 || len(frame.Rectangles) != 2*want+1 || len(labels) != 2 || int(labels[0].ShapesBefore) != want || int(labels[1].ShapesBefore) != 2*want+1 {
			t.Fatalf("alpha %g produced %d shapes and labels %+v", alpha, len(frame.Rectangles), labels)
		}
		if b.ClippedTriangles()[2*want].Shade[1] != white {
			t.Fatal("lost the last visible gradient stop")
		}
	}
}

func TestRectangleRunsRespectPaintOrderAndClip(t *testing.T) {
	var c gfx.Canvas
	b := New(&c)
	r := gfx.Rect{Width: 36, Height: 18}
	white := gfx.RGB(255, 255, 255)
	label := func(value string) { c.Label(value, r, gfx.TextStyle{Size: 11, Color: white}) }
	for count := range 32 {
		c.Reset()
		c.BeginFrame()
		label("start")
		c.Clip(gfx.Rect{Width: 99, Height: 44})
		for range count {
			c.Fill(r, white)
		}
		c.Unclip()
		c.AppendTriangle(gfx.Triangle{Points: [3]gfx.Point{{}, {X: 8}, {Y: 8}}, Color: white})
		c.Shadow(r, 2, gfx.ShadowStyle{Blur: 2}, white)
		c.DrawBitmap(opaqueBitmap(7, 1, 4, 4), r)
		label("middle")
		c.Fill(r, white)
		c.Clip(gfx.Rect{Width: 12, Height: 9})
		c.Fill(r, white)
		c.Unclip()
		label("last")
		c.EndFrame()
		// Equal order is possible for a vectorized border and its backing.
		order := c.Triangles()[0].Order
		c.Shadows()[0].Order = order
		c.Images()[0].Order = order
		c.Texts()[1].Order = order
		if count != 0 {
			c.Rectangles()[count-1].Order = order
		}
		for pass := range 2 {
			frame, err := b.Build()
			if err != nil {
				t.Fatal(err)
			}
			if len(frame.Rectangles) != count+4 || frame.Rectangles[count].Kind != scene.KindTriangle || frame.Rectangles[count+1].Kind != scene.KindShadow {
				t.Fatalf("bad shape order for %d rectangles", count)
			}
			labels := b.Labels()
			if len(labels) != 4 || labels[0].ShapesBefore != 0 || labels[1].ShapesBefore != uint32(count+2) || len(labels[1].Bitmap) == 0 || labels[2].Value != "middle" || labels[2].ShapesBefore != uint32(count+2) || labels[3].ShapesBefore != uint32(count+4) {
				t.Fatalf("bad label order for %d rectangles", count)
			}
			if count != 0 && (!c.Rectangles()[0].HasClip || b.ClippedRectangles()[0].HasClip) {
				t.Fatal("clip lost from source or not elided in output")
			}
			if !b.ClippedRectangles()[count+1].HasClip {
				t.Fatal("partial clip elided")
			}
			if pass == 1 && len(frame.TextLabels) != 0 {
				t.Fatal("unchanged labels published twice")
			}
		}
	}
}

func TestLastCanvasOrderIsNotAnEmptyStream(t *testing.T) {
	var c gfx.Canvas
	white := gfx.RGB(255, 255, 255)
	r := gfx.Rect{Width: 32, Height: 16}
	c.Fill(r, white)
	c.AppendTriangle(gfx.Triangle{Points: [3]gfx.Point{{}, {X: 8}, {Y: 8}}, Color: white})
	c.Shadow(r, 1, gfx.ShadowStyle{Blur: 1}, white)
	c.DrawBitmap(opaqueBitmap(4, 1, 4, 4), r)
	c.Label("end", r, gfx.TextStyle{Size: 11, Color: white})
	const last = ^uint32(0)
	c.Rectangles()[0].Order = last
	c.Shadows()[0].Order = last
	c.Triangles()[0].Order = last
	c.Images()[0].Order = last
	c.Texts()[0].Order = last
	b := New(&c)
	frame, err := b.Build()
	if err != nil || len(frame.Rectangles) != 3 || len(frame.TextLabels) != 2 || frame.TextLabels[1].Value != "end" || frame.TextLabels[1].ShapesBefore != 3 {
		t.Fatalf("incomplete frame at maximum order: %v", err)
	}
}

func TestTriangleRunsRespectPaintOrderAndClip(t *testing.T) {
	var c gfx.Canvas
	b := New(&c)
	r := gfx.Rect{Width: 36, Height: 18}
	white := gfx.RGB(255, 255, 255)
	face := gfx.Triangle{Points: [3]gfx.Point{{}, {X: 12}, {Y: 12}}, Color: white}
	c.Clip(r)
	for range 4 {
		c.AppendTriangle(face)
	}
	c.Unclip()
	c.Fill(r, white)
	c.Clip(gfx.Rect{Width: 8, Height: 8})
	c.AppendTriangle(face)
	c.Unclip()
	c.Shadow(r, 1, gfx.ShadowStyle{Blur: 1}, white)
	c.Label("middle", r, gfx.TextStyle{Size: 11, Color: white})
	c.AppendTriangle(face)
	c.DrawBitmap(opaqueBitmap(2, 1, 4, 4), r)
	c.AppendTriangle(face)
	c.Triangles()[1].Color.Alpha = 0
	c.Rectangles()[0].Order = c.Triangles()[4].Order
	c.Shadows()[0].Order = c.Triangles()[4].Order
	c.Texts()[0].Order = c.Triangles()[4].Order
	c.Images()[0].Order = c.Triangles()[5].Order
	for range 2 {
		frame, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		shapes := frame.Rectangles
		if len(shapes) != 8 || shapes[3].Kind == scene.KindTriangle || shapes[4].Kind != scene.KindTriangle || shapes[5].Kind != scene.KindShadow || shapes[7].Kind != scene.KindTriangle {
			t.Fatal("triangle run crossed a rectangle or shadow")
		}
		labels := b.Labels()
		if len(labels) != 2 || labels[0].ShapesBefore != 6 || labels[1].ShapesBefore != 7 {
			t.Fatal("triangle run crossed a label or bitmap")
		}
		if !c.Triangles()[0].HasClip || b.ClippedTriangles()[0].HasClip || !b.ClippedTriangles()[3].HasClip {
			t.Fatal("incorrect clip on source or output")
		}
	}
}

func TestTriangleReservationKeepsFeatherAtClipEdgeInPaintOrder(t *testing.T) {
	var canvas gfx.Canvas
	canvas.SetPixelScale(1)
	builder := New(&canvas)
	white := gfx.RGB(255, 255, 255)
	canvas.Clip(gfx.Rect{Width: 10, Height: 4})
	paint := func(x float32, edges uint8) {
		canvas.AppendTriangle(gfx.Triangle{
			Points:   [3]gfx.Point{{X: x, Y: 1}, {X: x + 1, Y: 1}, {X: x, Y: 2}},
			Color:    white,
			EdgeMask: edges,
		})
	}
	paint(1, 0)
	paint(10.25, 0) // Outside without feathering.
	paint(10.25, 7) // Only the feathered edge is inside the clip.
	canvas.Label("middle", gfx.Rect{Width: 9, Height: 4}, gfx.TextStyle{Size: 11, Color: white})
	paint(10.25, 7)
	paint(2, 0)
	canvas.Unclip()

	frame, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	faces := builder.ClippedTriangles()
	if len(faces) != 4 || len(frame.Rectangles) != 4 {
		t.Fatalf("kept %d triangles and drew %d shapes, want four of each", len(faces), len(frame.Rectangles))
	}
	for i, wantX := range []float32{1, 10.25, 10.25, 2} {
		if wantCut := i == 1 || i == 2; faces[i].Points[0].X != wantX || faces[i].HasClip != wantCut {
			t.Fatalf("triangle %d has x=%g and scissor=%v, want x=%g and scissor=%v", i, faces[i].Points[0].X, faces[i].HasClip, wantX, wantCut)
		}
	}
	if len(frame.TextLabels) != 1 || frame.TextLabels[0].ShapesBefore != 2 {
		t.Fatalf("label moved in paint order: %+v", frame.TextLabels)
	}
}

// Fractional line heights (such as 18.5 for 11.5pt text) must reach the
// backends intact so Ceil(Height * scale) and platform.TextBaseline agree with
// gfx.Canvas.LabelBaseline at every display scale.
func TestTextLabelPreservesFractionalHeightForBaseline(t *testing.T) {
	white := gfx.RGB(255, 255, 255)
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		for _, size := range []float32{11, 11.5, 12, 12.5} {
			var canvas gfx.Canvas
			canvas.SetPixelScale(scale)
			bounds := gfx.Rect{X: 10, Y: 7.25, Width: 60, Height: size + 7}
			style := gfx.TextStyle{Size: size, Color: white}
			canvas.Label("88%", bounds, style)

			builder := New(&canvas)
			if _, err := builder.Build(); err != nil {
				t.Fatalf("scale %v size %v Build: %v", scale, size, err)
			}
			labels := builder.Labels()
			if len(labels) != 1 {
				t.Fatalf("scale %v size %v: labels = %d, want 1", scale, size, len(labels))
			}
			got := labels[0]
			if got.Height != bounds.Height {
				t.Fatalf("scale %v size %v: label.Height = %v, want %v", scale, size, got.Height, bounds.Height)
			}
			rows := int(math.Ceil(float64(got.Height * scale)))
			renderedRow := platform.TextBaseline(got, rows, scale)
			layoutRow := int(math.Round(float64(canvas.LabelBaseline(gfx.Rect{Height: bounds.Height}, style) * scale)))
			if renderedRow != layoutRow {
				t.Errorf("scale %v size %v: rendered baseline row %d != layout baseline row %d (rows=%d)", scale, size, renderedRow, layoutRow, rows)
			}
		}
	}
}
