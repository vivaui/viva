//go:build js && wasm

package web

import (
	"syscall/js"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/bidi"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// bitmapKey identifies a retained bitmap picture.
type bitmapKey struct {
	id            uint64
	version       uint32
	width, height int
	stride        int
	hash          uint64
}

// tintedBitmapKey identifies a cached RGB-tinted copy of a retained bitmap.
type tintedBitmapKey struct {
	bitmap  bitmapKey
	r, g, b uint8
}

// render repaints the frame the painter built into the 2D context.
func (runtime *runtime) render() {
	clock := &runtime.clock
	clock.begin()
	runtime.paths.beginFrame()
	if runtime.painter.dirty {
		runtime.painter.dirty = false
		runtime.a11y.sync(runtime.painter.accessibility, runtime.painter.focus.Focused())
		id, input := runtime.painter.activeTextInput()
		runtime.a11y.text.sync(id, input, runtime.textInputChanged)
	}
	clock.lap(&clock.a11y)
	if err := runtime.painter.frameErr; err != nil {
		js.Global().Get("console").Call("error", "viva: frame: "+err.Error())
		runtime.painter.frameErr = nil
	}
	if runtime.gl != nil {
		if err := runtime.gl.Draw(runtime.painter.frame, runtime.painter.labels, runtime.painter.clear); err != nil {
			if err == errContextLost {
				runtime.fallbackToCanvas2D(err.Error())
			} else {
				js.Global().Get("console").Call("error", "viva: webgl2: "+err.Error())
			}
		}
	} else {
		context := runtime.context
		context.Call("save")
		context.Call("scale", runtime.dpr, runtime.dpr)
		context.Set("fillStyle", cssColor(runtime.painter.clear))
		context.Call("fillRect", 0, 0, runtime.painter.width, runtime.painter.height)
		runtime.drawFrame()
		context.Call("restore")
	}
	runtime.painter.presented()
	runtime.paths.endFrame()
	rectangles, triangles, texts := frameCounts(runtime.painter.frame, runtime.painter.labels)
	clock.end(rectangles, triangles, texts, len(runtime.painter.accessibility), runtime.paths.built, runtime.paths.reused)
	if delay, ok := runtime.canvas.NextFrame(); ok {
		runtime.scheduleFrame(delay)
	}
}

// frameCounts reports how many primitives the last frame carried, for the
// page's statistics.
func frameCounts(frame platform.Frame, labels []platform.TextLabel) (rectangles, triangles, texts int) {
	for _, instance := range frame.Rectangles {
		switch instance.Kind {
		case scene.KindTriangle:
			triangles++
		default:
			rectangles++
		}
	}
	for _, label := range labels {
		if label.BitmapWidth <= 0 || label.BitmapHeight <= 0 || len(label.Bitmap) == 0 && label.BitmapID == 0 {
			texts++
		}
	}
	return rectangles, triangles, texts
}

// drawFrame interleaves the shape batches and labels in the order the
// application painted them.
func (runtime *runtime) drawFrame() {
	frame := runtime.painter.frame
	labels := runtime.painter.labels
	batches := render.GroupBatches(runtime.batches[:0], frame.Rectangles)
	runtime.batches = batches
	order := runtime.labelOrder[:0]
	for _, label := range labels {
		order = append(order, render.LabelOrder{Layer: label.Layer, ShapesBefore: label.ShapesBefore})
	}
	runtime.labelOrder = order
	plan, scratch := render.PlanWithOrder(runtime.plan[:0], runtime.planOrder, batches, order)
	runtime.plan, runtime.planOrder = plan, scratch
	for _, op := range plan {
		switch op.Kind {
		case render.PlanShapes:
			runtime.drawShapes(frame.Rectangles[op.First:op.First+op.Count], op.Clipped, op.Clip)
		case render.PlanLabels:
			if op.Label >= 0 && op.Label < len(labels) {
				runtime.drawLabel(labels[op.Label])
			}
		}
	}
}

// drawShapes paints one batch of instances, clipped to the batch's clip.
func (runtime *runtime) drawShapes(instances []render.Rectangle, clipped bool, clip scene.Rect) {
	context := runtime.context
	if clipped {
		context.Call("save")
		clipRect(context, gfx.Rect{X: clip.X, Y: clip.Y, Width: clip.Width, Height: clip.Height})
	}
	for index := 0; index < len(instances); {
		instance := instances[index]
		switch instance.Kind {
		case scene.KindShadow:
			drawShadow(context, gfx.Shadow{
				Bounds: gfx.Rect{X: instance.Bounds.X, Y: instance.Bounds.Y, Width: instance.Bounds.Width, Height: instance.Bounds.Height},
				Radius: instance.Radius,
				Color:  gfxColor(instance.Color),
				Style: gfx.ShadowStyle{
					OffsetX: instance.Shadow.OffsetX, OffsetY: instance.Shadow.OffsetY,
					Blur: instance.Shadow.Blur, Spread: instance.Shadow.Spread,
				},
			}, runtime.dpr)
			index++
		case scene.KindTriangle:
			if instance.Shade.On {
				runtime.drawShadedTriangle(gfxTriangle(instance))
				index++
				continue
			}
			first := index
			run := runtime.triangles[:0]
			for index < len(instances) && instances[index].Kind == scene.KindTriangle &&
				!instances[index].Shade.On && instances[index].Color == instance.Color {
				run = append(run, gfxTriangle(instances[index]))
				index++
			}
			runtime.triangles = run
			if index > first {
				runtime.drawSolidRun(run)
			}
		default:
			drawRectangle(context, gfx.Rectangle{
				Bounds: gfx.Rect{X: instance.Bounds.X, Y: instance.Bounds.Y, Width: instance.Bounds.Width, Height: instance.Bounds.Height},
				Color:  gfxColor(instance.Color),
				Radius: instance.Radius,
			})
			index++
		}
	}
	if clipped {
		context.Call("restore")
	}
}

func gfxColor(color scene.Color) gfx.Color {
	return gfx.Color{Red: color.Red, Green: color.Green, Blue: color.Blue, Alpha: color.Alpha}
}

func platformColor(color platform.Color) gfx.Color {
	return gfx.Color{Red: float32(color.Red), Green: float32(color.Green), Blue: float32(color.Blue), Alpha: float32(color.Alpha)}
}

// opaqueColor is color drawn at full opacity, for a label whose own alpha is
// applied as a draw-time tint so a fading overlay reuses one text texture.
func opaqueColor(color platform.Color) gfx.Color {
	return gfx.Color{Red: float32(color.Red), Green: float32(color.Green), Blue: float32(color.Blue), Alpha: 1}
}

func gfxTriangle(instance render.Rectangle) gfx.Triangle {
	return gfx.Triangle{
		Points:   [3]gfx.Point{{X: instance.Points[0].X, Y: instance.Points[0].Y}, {X: instance.Points[1].X, Y: instance.Points[1].Y}, {X: instance.Points[2].X, Y: instance.Points[2].Y}},
		Color:    gfxColor(instance.Color),
		Shade:    [2]gfx.Color{gfxColor(instance.Shade.Colors[0]), gfxColor(instance.Shade.Colors[1])},
		Shaded:   instance.Shade.On,
		EdgeMask: instance.EdgeMask,
	}
}

// sameRun reports whether next continues the run that first began.
func sameRun(first, next gfx.Triangle) bool {
	return next.Layer == first.Layer && !next.Shaded && next.Color == first.Color &&
		next.HasClip == first.HasClip && next.ClipOf == first.ClipOf
}

// drawRectangle paints one rectangle.
func drawRectangle(context js.Value, rectangle gfx.Rectangle) {
	context.Set("fillStyle", cssColor(rectangle.Color))
	if rectangle.Radius > 0 {
		traceRoundedRect(context, rectangle.Bounds, rectangle.Radius)
		context.Call("fill")
	} else {
		context.Call("fillRect", rectangle.Bounds.X, rectangle.Bounds.Y, rectangle.Bounds.Width, rectangle.Bounds.Height)
	}
}

func (runtime *runtime) drawSolidRun(run []gfx.Triangle) {
	context := runtime.context
	first := run[0]
	context.Call("save")
	context.Call("translate", first.Points[0].X, first.Points[0].Y)
	context.Set("fillStyle", cssColor(first.Color))
	context.Call("fill", runtime.paths.path(run))
	context.Call("restore")
}

func (runtime *runtime) drawShadedTriangle(triangle gfx.Triangle) {
	context := runtime.context
	context.Set("fillStyle", triangleFill(context, triangle))
	context.Call("beginPath")
	context.Call("moveTo", triangle.Points[0].X, triangle.Points[0].Y)
	context.Call("lineTo", triangle.Points[1].X, triangle.Points[1].Y)
	context.Call("lineTo", triangle.Points[2].X, triangle.Points[2].Y)
	context.Call("closePath")
	context.Call("fill")
}

// drawLabel paints one platform text label: a bitmap, a fixed-pitch run line,
// or proportional text.
func (runtime *runtime) drawLabel(label platform.TextLabel) {
	if label.HasQuad {
		runtime.drawWarpedLabel(label)
		return
	}
	if label.BitmapWidth > 0 && label.BitmapHeight > 0 && (len(label.Bitmap) > 0 || label.BitmapID != 0) {
		runtime.drawBitmapLabel(label)
		return
	}
	if len(label.Runs) > 0 {
		runtime.drawLabelRuns(label)
		return
	}
	runtime.drawText(gfx.Text{
		Value: label.Value,
		Bounds: gfx.Rect{
			X: label.X + label.OriginX, Y: label.Y + label.OriginY,
			Width: label.Width, Height: label.Height,
		},
		Style: gfx.TextStyle{
			Size: label.FontSize, Weight: label.Weight, Italic: label.Italic, Face: label.Face,
			Color: platformColor(label.Color), Mono: label.Mono, MonoFace: label.MonoFace,
		},
		Baseline: label.Baseline,
		HasClip:  label.Clipped, ClipOf: gfx.Rect(label.Clip),
	})
}

// drawLabelRuns paints a fixed-pitch grid line from the labels a frame carries.
func (runtime *runtime) drawLabelRuns(label platform.TextLabel) {
	runtime.drawLabelRunsContext(runtime.context, label)
}

// drawLabelRunsContext is drawLabelRuns into an explicit 2D context, which the
// WebGL2 renderer uses to rasterize a grid label texture.
func (runtime *runtime) drawLabelRunsContext(context js.Value, label platform.TextLabel) {
	context.Call("save")
	defer context.Call("restore")
	if label.Clipped {
		clipRect(context, gfx.Rect(label.Clip))
	}
	clipRect(context, gfx.Rect{X: label.X + label.OriginX, Y: label.Y + label.OriginY, Width: label.Width, Height: label.Height})
	metrics := monoBaseline(context, label.FontSize, label.MonoFace)
	baseline := label.Y + label.OriginY + label.Baseline
	if label.Baseline <= 0 {
		baseline = label.Y + label.OriginY + (label.Height-metrics.Ascent-metrics.Descent)*0.5 + metrics.Ascent
	}
	context.Set("textBaseline", "alphabetic")
	offset := 0
	for _, run := range label.Runs {
		end := offset + int(run.Bytes)
		if run.Bytes < 0 || end > len(label.Value) {
			break
		}
		piece := label.Value[offset:end]
		offset = end
		left := label.X + label.OriginX + float32(run.Column)*label.CellWidth
		span := float32(run.Cells) * label.CellWidth
		context.Set("fillStyle", cssColor(run.Color))
		context.Set("font", cssMonoFont(label.FontSize, run.Weight, run.Italic, label.MonoFace))
		x := left
		if run.Cells > 0 && utf8.RuneCountInString(piece) == 1 {
			x = left + (span-float32(context.Call("measureText", piece).Get("width").Float()))/2
		}
		if run.Ligatures && printableASCII(piece) && len(piece) > 1 {
			if width := float32(context.Call("measureText", piece).Get("width").Float()); width > 0 && span > 0 {
				context.Call("save")
				context.Call("translate", left, 0)
				context.Call("scale", span/width, 1)
				context.Call("fillText", piece, 0, baseline)
				context.Call("restore")
			}
		} else if printableASCII(piece) && len(piece) > 1 {
			for index := range len(piece) {
				context.Call("fillText", piece[index:index+1], left+float32(index)*label.CellWidth, baseline)
			}
		} else {
			context.Call("fillText", piece, x, baseline)
		}
		if span > 0 {
			thickness := max(1, label.FontSize/14)
			if run.Underline {
				context.Call("fillRect", left, baseline+thickness, span, thickness)
			}
			if run.Strike {
				context.Call("fillRect", left, baseline-metrics.Ascent*0.35, span, thickness)
			}
		}
	}
}

// drawBitmapLabel paints an image label from its retained premultiplied BGRA
// pixels, converted once into an offscreen canvas.
func (runtime *runtime) drawBitmapLabel(label platform.TextLabel) {
	key := bitmapKey{id: label.BitmapID, version: label.BitmapVersion, width: label.BitmapWidth, height: label.BitmapHeight, stride: label.BitmapStride}
	if key.id == 0 {
		key.hash = fnvBytes(label.Bitmap)
	}
	canvas, ok := runtime.bitmaps[key]
	if !ok {
		if len(label.Bitmap) == 0 {
			return
		}
		canvas = runtime.bitmapCanvas(label)
		if canvas.IsUndefined() || canvas.IsNull() {
			return
		}
		if runtime.bitmaps == nil {
			runtime.bitmaps = make(map[bitmapKey]js.Value)
		}
		if len(runtime.bitmaps) > 64 {
			runtime.bitmaps = make(map[bitmapKey]js.Value)
		}
		runtime.bitmaps[key] = canvas
	}
	if label.HasImageTint {
		tint := label.ImageTint
		tintAlpha := min(max(tint.Alpha, 0), 1)
		if tintAlpha <= 0 || label.ImageFade >= 1 {
			return
		}
		tr := min(max(tint.Red, 0), 1)
		tg := min(max(tint.Green, 0), 1)
		tb := min(max(tint.Blue, 0), 1)
		if tr < 1 || tg < 1 || tb < 1 {
			canvas = runtime.tintedBitmapCanvas(key, canvas, label.BitmapWidth, label.BitmapHeight, tr, tg, tb)
			if canvas.IsUndefined() || canvas.IsNull() {
				return
			}
		}
		context := runtime.context
		x, y := label.X+label.OriginX, label.Y+label.OriginY
		needsRounded := label.ImageRadius > 0 && !label.HasQuad
		effAlpha := tintAlpha * (1 - label.ImageFade)
		needsAlpha := effAlpha < 1
		if needsRounded || needsAlpha {
			context.Call("save")
			defer context.Call("restore")
			if needsRounded {
				clipRounded(context, gfx.Rect{X: x, Y: y, Width: label.Width, Height: label.Height}, label.ImageRadius)
			}
			if needsAlpha {
				alpha := context.Get("globalAlpha").Float()
				context.Set("globalAlpha", alpha*float64(effAlpha))
			}
		}
		context.Call("drawImage", canvas, x, y, label.Width, label.Height)
		return
	}
	context := runtime.context
	x, y := label.X+label.OriginX, label.Y+label.OriginY
	needsRounded := label.ImageRadius > 0 && !label.HasQuad
	needsFade := label.ImageFade > 0
	if needsRounded || needsFade {
		context.Call("save")
		defer context.Call("restore")
		if needsRounded {
			clipRounded(context, gfx.Rect{X: x, Y: y, Width: label.Width, Height: label.Height}, label.ImageRadius)
		}
		if needsFade {
			alpha := context.Get("globalAlpha").Float()
			context.Set("globalAlpha", alpha*float64(1-label.ImageFade))
		}
	}
	context.Call("drawImage", canvas, x, y, label.Width, label.Height)
}

// tintedBitmapCanvas returns a cached offscreen canvas holding source
// multiplied by straight RGB (tr, tg, tb) while preserving the source alpha.
// Alpha tinting and fade are applied via globalAlpha at draw time.
func (runtime *runtime) tintedBitmapCanvas(base bitmapKey, source js.Value, width, height int, tr, tg, tb float32) js.Value {
	tkey := tintedBitmapKey{
		bitmap: base,
		r:      uint8(tr*255 + 0.5),
		g:      uint8(tg*255 + 0.5),
		b:      uint8(tb*255 + 0.5),
	}
	if cached, ok := runtime.tintedBitmaps[tkey]; ok {
		return cached
	}
	canvas := runtime.document.Call("createElement", "canvas")
	canvas.Set("width", width)
	canvas.Set("height", height)
	context := canvas.Call("getContext", "2d")
	if !context.Truthy() {
		return js.Undefined()
	}
	// Canvas multiply blends the tint into transparent edges. Multiply
	// straight channels once per cached tint and leave coverage alone.
	image := source.Call("getContext", "2d").Call("getImageData", 0, 0, width, height)
	bytes := image.Get("data")
	rgba := make([]byte, width*height*4)
	js.CopyBytesToGo(rgba, bytes)
	for i := 0; i < len(rgba); i += 4 {
		rgba[i] = byte((int(rgba[i])*int(tkey.r) + 127) / 255)
		rgba[i+1] = byte((int(rgba[i+1])*int(tkey.g) + 127) / 255)
		rgba[i+2] = byte((int(rgba[i+2])*int(tkey.b) + 127) / 255)
	}
	js.CopyBytesToJS(bytes, rgba)
	context.Call("putImageData", image, 0, 0)
	if runtime.tintedBitmaps == nil {
		runtime.tintedBitmaps = make(map[tintedBitmapKey]js.Value)
	}
	if len(runtime.tintedBitmaps) > 64 {
		runtime.tintedBitmaps = make(map[tintedBitmapKey]js.Value)
	}
	runtime.tintedBitmaps[tkey] = canvas
	return canvas
}

// clipRounded clips the 2D context to a rounded rectangle: the same corners the
// GPU backends cut an image's picture by.
func clipRounded(context js.Value, bounds gfx.Rect, radius float32) {
	context.Call("beginPath")
	radius = min(radius, min(bounds.Width, bounds.Height)*0.5)
	if roundRect := context.Get("roundRect"); roundRect.Type() == js.TypeFunction {
		context.Call("roundRect", bounds.X, bounds.Y, bounds.Width, bounds.Height, radius)
		context.Call("clip")
		return
	}
	x, y, w, h := bounds.X, bounds.Y, bounds.Width, bounds.Height
	context.Call("moveTo", x+radius, y)
	context.Call("lineTo", x+w-radius, y)
	context.Call("arcTo", x+w, y, x+w, y+radius, radius)
	context.Call("lineTo", x+w, y+h-radius)
	context.Call("arcTo", x+w, y+h, x+w-radius, y+h, radius)
	context.Call("lineTo", x+radius, y+h)
	context.Call("arcTo", x, y+h, x, y+h-radius, radius)
	context.Call("lineTo", x, y+radius)
	context.Call("arcTo", x, y, x+radius, y, radius)
	context.Call("closePath")
	context.Call("clip")
}

// bitmapCanvas converts a label's premultiplied BGRA pixels into an offscreen
// canvas holding straight RGBA, which Canvas2D composites as it drew the source.
func (runtime *runtime) bitmapCanvas(label platform.TextLabel) js.Value {
	width, height := label.BitmapWidth, label.BitmapHeight
	if width <= 0 || height <= 0 || label.BitmapStride < width*4 {
		return js.Undefined()
	}
	rgba := make([]byte, width*height*4)
	for y := 0; y < height; y++ {
		source := label.Bitmap[y*label.BitmapStride:]
		target := rgba[y*width*4:]
		for x := 0; x < width; x++ {
			b, g, r, a := source[x*4], source[x*4+1], source[x*4+2], source[x*4+3]
			if a == 255 {
				target[x*4], target[x*4+1], target[x*4+2], target[x*4+3] = r, g, b, 255
				continue
			}
			if a == 0 {
				continue
			}
			target[x*4] = byte(int(r) * 255 / int(a))
			target[x*4+1] = byte(int(g) * 255 / int(a))
			target[x*4+2] = byte(int(b) * 255 / int(a))
			target[x*4+3] = a
		}
	}
	canvas := runtime.document.Call("createElement", "canvas")
	canvas.Set("width", width)
	canvas.Set("height", height)
	context := canvas.Call("getContext", "2d")
	bytes := js.Global().Get("Uint8ClampedArray").New(len(rgba))
	js.CopyBytesToJS(bytes, rgba)
	image := js.Global().Get("ImageData").New(bytes, width, height)
	context.Call("putImageData", image, 0, 0)
	return canvas
}

func fnvBytes(data []byte) uint64 {
	const (
		offset = 14695981039346656037
		prime  = 1099511628211
	)
	hash := uint64(offset)
	for _, b := range data {
		hash ^= uint64(b)
		hash *= prime
	}
	return hash
}

// drawText paints one text line. A line that cannot overflow its box (no outer
// clip, left to right, narrower and no taller than the box) is drawn directly;
// any other line is clipped to its box inside its own saved state.
func (runtime *runtime) drawText(text gfx.Text) {
	runtime.drawTextContext(runtime.context, text)
}

// drawTextContext is drawText into an explicit 2D context, which the WebGL2
// renderer uses to rasterize a label texture.
func (runtime *runtime) drawTextContext(context js.Value, text gfx.Text) {
	context.Call("save")
	defer context.Call("restore")
	context.Set("textBaseline", "alphabetic")
	context.Set("textAlign", "left")
	context.Set("direction", "ltr")
	if text.RunCount > 0 {
		runtime.drawRuns(text)
		return
	}
	var style textStyleState
	metrics := runtime.metrics.baseline(text.Style.Size, text.Style.Face)
	baseline := runtime.canvas.LabelBaseline(gfx.Rect{Height: text.Bounds.Height}, gfx.TextStyle{Size: text.Style.Size})
	if text.Style.Mono {
		baseline = text.Baseline
		if baseline <= 0 {
			mono := monoBaseline(context, text.Style.Size, text.Style.MonoFace)
			baseline = (text.Bounds.Height-mono.Ascent-mono.Descent)*0.5 + mono.Ascent
		}
	}
	y := text.Bounds.Y + baseline
	// The line is drawn whole, in the font and direction the text engine measured it
	// with. The base direction of a right-to-left paragraph puts the
	// punctuation around it on the side the paragraph puts it.
	rtl := bidi.BaseDirection(text.Value) == bidi.RTL
	// Italic text takes the clipped path below: its width is not the regular face's that
	// the fit test here measures, and the path draws it in the font the engine measured.
	if !text.HasClip && !rtl && !text.Style.Italic && metrics.Ascent+metrics.Descent <= text.Bounds.Height &&
		runtime.metrics.width(text.Value, text.Style.Size, text.Style.Weight, text.Style.Face)+fitMargin <= text.Bounds.Width {
		style.apply(context, text.Style)
		context.Call("fillText", text.Value, text.Bounds.X, y)
		return
	}
	context.Call("save")
	if text.HasClip {
		clipRect(context, text.ClipOf)
	}
	clipRect(context, text.Bounds)
	context.Set("fillStyle", cssColor(text.Style.Color))
	if text.Style.Mono {
		context.Set("font", cssMonoFont(text.Style.Size, text.Style.Weight, text.Style.Italic, text.Style.MonoFace))
	} else {
		context.Set("font", cssFaceFont(text.Style.Size, text.Style.Weight, text.Style.Italic, text.Style.Face))
	}
	if rtl {
		context.Set("direction", "rtl")
	}
	context.Call("fillText", text.Value, text.Bounds.X, y)
	context.Call("restore")
}

// fitMargin is the room, in pixels, a line must leave in its box to skip the clip:
// glyphs overhang their advance a little, and a clip would cut that.
const fitMargin = 2

// textStyleState is the fill and font a context currently holds, so a run of lines
// in one style sets them once. The zero value matches nothing.
type textStyleState struct {
	set      bool
	color    gfx.Color
	size     float32
	weight   float32
	italic   bool
	face     gfx.FontFace
	mono     bool
	monoFace gfx.MonoFace
}

func (state *textStyleState) apply(context js.Value, style gfx.TextStyle) {
	if state.set && state.color == style.Color && state.size == style.Size && state.weight == style.Weight && state.italic == style.Italic && state.face == style.Face && state.mono == style.Mono && state.monoFace == style.MonoFace {
		return
	}
	if !state.set || state.color != style.Color {
		context.Set("fillStyle", cssColor(style.Color))
	}
	if !state.set || state.size != style.Size || state.weight != style.Weight || state.italic != style.Italic || state.face != style.Face || state.mono != style.Mono || state.monoFace != style.MonoFace {
		if style.Mono {
			context.Set("font", cssMonoFont(style.Size, style.Weight, style.Italic, style.MonoFace))
		} else {
			context.Set("font", cssFaceFont(style.Size, style.Weight, style.Italic, style.Face))
		}
	}
	*state = textStyleState{set: true, color: style.Color, size: style.Size, weight: style.Weight, italic: style.Italic, face: style.Face, mono: style.Mono, monoFace: style.MonoFace}
}
