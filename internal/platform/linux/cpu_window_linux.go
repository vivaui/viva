package linux

import (
	"bytes"
	"fmt"
	"math"
	"time"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/windowframe"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// cpuImageStrip bounds one PutImage request at the same size the cursor picture
// uses, under any server's request limit.
const cpuImageStrip = 32 * 1024

// cpuWindowRenderer draws a window with the CPU rasterizer when the machine has
// no usable hardware Vulkan device (ADR 0075). The retained scene tracks the
// damage; a present paints the damage into the canvas and copies it to the X
// window with PutImage, which needs no graphics driver. A window with a drawn
// frame also composes the content over its shadow in a 32-bit canvas and masks
// the content's rounded corners (ADR 0076). It is not safe for concurrent use,
// like the rest of the window.
type cpuWindowRenderer struct {
	scene    *softScene
	services *textServices
	win      *window
	gc       uint32
	// depth is the window's drawable depth, fixed at creation: the root depth,
	// or 32 for a window whose frame Viva draws with a 32-bit visual.
	depth uint8
	// margin is the frame margin in device pixels, 0 without a drawn frame.
	// width and height are the window's device size, including the margin.
	margin        uint32
	width, height uint32
	scale         float32
	// out is the composed window picture when there is a margin: the content
	// over the shadow, with the corners round. Without a margin the scene's
	// canvas is presented directly.
	out         *raster.Canvas
	frameDrawer raster.Rasterizer
	// cornerBox and cornerShadow keep the shadow under the four corner squares,
	// captured before the content covers it, so a damaged corner is composed
	// again from the content and the shadow instead of from the previous result.
	cornerBox    [4]windowframe.Box
	cornerShadow [4][]byte
	// full says the next present composes the whole window again.
	full bool
	// shm shares the retained output image with the server when possible.
	// noSHM stops attempts on a connection that cannot use shared images.
	shm          *xImageSegment
	sharedCanvas *raster.Canvas
	noSHM        bool
	// scratch is where a damaged rectangle narrower than the canvas is packed
	// row by row, because PutImage takes a rectangle without a stride.
	// lastUpload paces the idle trim of this buffer, the scene's spare pictures,
	// and a shared canvas whose image the X server has already copied.
	scratch    []byte
	lastUpload time.Time
	trimDue    bool
	// checked is set after the first request was checked with the server, so a
	// wrong depth or drawable fails once with the server's reason instead of
	// quietly drawing nothing.
	checked  bool
	presents uint64
	rebuilds uint64
	partials uint64
}

func newCPUWindowRenderer(win *window, scale float32, clear platform.Color, rectangles []render.Rectangle, labels []platform.TextLabel) (*cpuWindowRenderer, error) {
	if win.width == 0 || win.height == 0 || win.width > math.MaxUint16 || win.height > math.MaxUint16 {
		return nil, fmt.Errorf("linux: invalid CPU window size %dx%d", win.width, win.height)
	}
	services, err := newLabelTextServices()
	if err != nil {
		return nil, err
	}
	contentWidth, contentHeight := windowframe.ContentSize(win.width, win.margin), windowframe.ContentSize(win.height, win.margin)
	scene, err := newSoftScene(services, int(contentWidth), int(contentHeight), scale, clear, rectangles, labels)
	if err != nil {
		services.close()
		return nil, err
	}
	gc := win.api.generateID(win.connection)
	if err := win.checkRequest("create window drawing context", win.api.createGC(win.connection, gc, win.id, 0, nil)); err != nil {
		scene.Close()
		services.close()
		return nil, err
	}
	renderer := &cpuWindowRenderer{
		scene: scene, services: services, win: win, gc: gc, depth: win.depth,
		margin: win.margin, width: win.width, height: win.height, scale: max(scale, 1), full: true,
	}
	if renderer.margin > 0 {
		renderer.out = &raster.Canvas{Width: int(win.width), Height: int(win.height)}
	}
	return renderer, nil
}

// apply takes a frame into the retained scene. Painting waits for present, as
// the GPU renderer's command recording does.
func (renderer *cpuWindowRenderer) apply(frame platform.Frame) (bool, error) {
	return renderer.scene.Apply(frame)
}

// stage is apply: staging exists to defer GPU command recording, and the CPU
// records nothing until present.
func (renderer *cpuWindowRenderer) stage(frame platform.Frame) (bool, error) {
	return renderer.scene.Apply(frame)
}

func (renderer *cpuWindowRenderer) present() error {
	if renderer.full || renderer.scene.Pending() {
		renderer.prepareSharedCanvas()
		if done, err := renderer.presentSurround(); done || err != nil {
			return err
		}
	}
	damage := renderer.scene.Paint()
	if renderer.margin == 0 {
		if len(damage) == 0 {
			return nil
		}
		renderer.presents++
		if renderer.full {
			renderer.full = false
			renderer.rebuilds++
		} else {
			renderer.partials++
		}
		for _, box := range damage {
			if err := renderer.push(renderer.scene.Canvas, box); err != nil {
				return err
			}
		}
		renderer.win.api.flush(renderer.win.connection)
		return nil
	}
	if renderer.full {
		if renderer.out.Pix == nil {
			renderer.out.Resize(int(renderer.width), int(renderer.height))
		}
		renderer.composeAll()
		renderer.full = false
		renderer.presents++
		renderer.rebuilds++
		if err := renderer.push(renderer.out, renderer.out.Bounds()); err != nil {
			return err
		}
		renderer.win.api.flush(renderer.win.connection)
		return nil
	}
	if len(damage) == 0 {
		return nil
	}
	renderer.presents++
	renderer.partials++
	offset := int(renderer.margin)
	for _, box := range damage {
		renderer.composeDamage(box)
		if err := renderer.push(renderer.out, render.Scissor{
			Left: box.Left + offset, Top: box.Top + offset,
			Right: box.Right + offset, Bottom: box.Bottom + offset,
		}); err != nil {
			return err
		}
	}
	renderer.win.api.flush(renderer.win.connection)
	return nil
}

func (renderer *cpuWindowRenderer) presentFull() error {
	renderer.scene.DamageAll()
	renderer.full = true
	return renderer.present()
}

// composeAll draws the whole window again: the shadow, the content over it, and
// the rounded corners where the two meet.
func (renderer *cpuWindowRenderer) composeAll() {
	if renderer.out == nil {
		return
	}
	renderer.frameDrawer.Draw(renderer.out,
		raster.Params{Scale: renderer.scale},
		[]render.Rectangle{renderer.shadowRectangle()}, nil)
	renderer.cacheCorners()
	renderer.composeDamage(renderer.scene.Canvas.Bounds())
}

// composeDamage intersects both canvases. During a resize the logical
// one-pixel minimum can lie entirely outside the actual drawable.
func (renderer *cpuWindowRenderer) composeDamage(damage render.Scissor) {
	src, out := renderer.scene.Canvas, renderer.out
	offset := int(renderer.margin)
	damage = intersectDamage(damage, src.Bounds())
	damage = intersectDamage(damage, render.Scissor{Right: out.Width - offset, Bottom: out.Height - offset})
	if damage.Left >= damage.Right || damage.Top >= damage.Bottom {
		return
	}
	for row := damage.Top; row < damage.Bottom; row++ {
		from := row*src.Stride + damage.Left*4
		to := (offset+row)*out.Stride + (offset+damage.Left)*4
		copy(out.Pix[to:], src.Pix[from:from+(damage.Right-damage.Left)*4])
	}
	dest := render.Scissor{Left: damage.Left + offset, Top: damage.Top + offset, Right: damage.Right + offset, Bottom: damage.Bottom + offset}
	for index, box := range renderer.cornerBox {
		part := intersectDamage(dest, scissorOfBox(box))
		if part.Right > part.Left && part.Bottom > part.Top {
			renderer.maskCorner(index, part)
		}
	}
}

// shadowRectangle is the shadow the drawn frame casts: the content's rounded
// rectangle, offset down and blurred, with the caster cut out by the rasterizer.
func (renderer *cpuWindowRenderer) shadowRectangle() render.Rectangle {
	box := windowframe.Content(renderer.width, renderer.height, renderer.margin)
	scale := renderer.scale
	return render.Rectangle{
		Kind:   scene.KindShadow,
		Bounds: scene.Rect{X: float32(box.X) / scale, Y: float32(box.Y) / scale, Width: float32(box.Width) / scale, Height: float32(box.Height) / scale},
		Radius: windowframe.RadiusLogical,
		Color:  scene.Color{Alpha: windowframe.ShadowAlpha},
		Shadow: scene.Shadow{OffsetY: windowframe.ShadowOffset, Blur: windowframe.ShadowBlur},
	}
}

// cacheCorners keeps the shadow under the four corner squares before the
// content covers it, and the boxes those squares occupy.
func (renderer *cpuWindowRenderer) cacheCorners() {
	renderer.cornerBox = windowframe.Corners(renderer.width, renderer.height, renderer.margin, windowframe.RadiusLogical*renderer.scale)
	for index, box := range renderer.cornerBox {
		box = clampBox(box, renderer.out)
		renderer.cornerBox[index] = box
		width, height := int(box.Width), int(box.Height)
		if width <= 0 || height <= 0 {
			renderer.cornerShadow[index] = nil
			continue
		}
		need := width * height * 4
		if cap(renderer.cornerShadow[index]) < need {
			renderer.cornerShadow[index] = make([]byte, need)
		}
		shadow := renderer.cornerShadow[index][:need]
		for row := 0; row < height; row++ {
			from := (int(box.Y)+row)*renderer.out.Stride + int(box.X)*4
			copy(shadow[row*width*4:(row+1)*width*4], renderer.out.Pix[from:from+width*4])
		}
		renderer.cornerShadow[index] = shadow
	}
}

// maskCorner composes the content over the cached shadow in one corner square,
// where the rounded corner's antialiased edge blends the two.
func (renderer *cpuWindowRenderer) maskCorner(index int, area render.Scissor) {
	box, shadow := renderer.cornerBox[index], renderer.cornerShadow[index]
	if len(shadow) == 0 {
		return
	}
	width := int(box.Width)
	if width <= 0 {
		return
	}
	src, out := renderer.scene.Canvas, renderer.out
	offset := int(renderer.margin)
	rect := scene.Rect{X: float32(offset) / renderer.scale, Y: float32(offset) / renderer.scale, Width: float32(src.Width) / renderer.scale, Height: float32(src.Height) / renderer.scale}
	for y := area.Top; y < area.Bottom; y++ {
		for x := area.Left; x < area.Right; x++ {
			coverage := raster.Coverage(rect, windowframe.RadiusLogical, renderer.scale, x, y)
			shadowAt := ((y-int(box.Y))*width + (x - int(box.X))) * 4
			contentAt := (y-offset)*src.Stride + (x-offset)*4
			pixel := y*out.Stride + x*4
			for channel := 0; channel < 4; channel++ {
				content := src.Pix[contentAt+channel]
				out.Pix[pixel+channel] = byte(float32(content)*coverage + float32(shadow[shadowAt+channel])*(1-coverage) + 0.5)
			}
		}
	}
}

// push copies a damaged rectangle to the window. Prefer a shared image for
// large local transfers. Ordinary PutImage sends bounded strips and needs a
// packing buffer only for rectangles narrower than the canvas.
func (renderer *cpuWindowRenderer) push(canvas *raster.Canvas, damage render.Scissor) error {
	return renderer.upload(canvas, damage, false)
}

func (renderer *cpuWindowRenderer) upload(canvas *raster.Canvas, damage render.Scissor, fence bool) error {
	left, top := max(damage.Left, 0), max(damage.Top, 0)
	right, bottom := min(damage.Right, canvas.Width), min(damage.Bottom, canvas.Height)
	if right <= left || bottom <= top {
		return nil
	}
	width, rows := right-left, bottom-top
	if left > math.MaxInt16 || top+rows-1 > math.MaxInt16 {
		return fmt.Errorf("linux: window image at %d,%d is beyond the X11 coordinate range", left, top)
	}
	need := width * rows * 4
	if canvas == renderer.sharedCanvas && (fence || need >= cpuSharedImageMin) {
		win := renderer.win
		cookie := renderer.shm.put(win.connection, win.id, renderer.gc,
			uint16(canvas.Width), uint16(canvas.Height), uint16(left), uint16(top),
			uint16(width), uint16(rows), int16(left), int16(top), renderer.depth,
			xcbImageFormatZPixmap, 0, renderer.shm.id, 0)
		if err := win.checkRequest("put shared canvas", cookie); err == nil {
			renderer.lastUpload, renderer.trimDue = time.Now(), true
			return nil
		}
		// Keep the last image when the connection can no longer use MIT-SHM.
		canvas.Pix = bytes.Clone(canvas.Pix)
		renderer.sharedCanvas = nil
		renderer.disableSHM()
	}
	var pixels []byte
	if left == 0 && width == canvas.Width {
		pixels = canvas.Pix[top*canvas.Stride : (top+rows)*canvas.Stride]
	} else {
		if cap(renderer.scratch) < need {
			renderer.scratch = make([]byte, need)
		}
		pixels = renderer.scratch[:need]
		renderer.lastUpload, renderer.trimDue = time.Now(), true
		for row := range rows {
			from := (top+row)*canvas.Stride + left*4
			copy(pixels[row*width*4:], canvas.Pix[from:from+width*4])
		}
	}
	stripRows := max(cpuImageStrip/(width*4), 1)
	for row := 0; row < rows; row += stripRows {
		count := min(stripRows, rows-row)
		strip := pixels[row*width*4 : (row+count)*width*4]
		cookie := renderer.win.api.putImage(renderer.win.connection, xcbImageFormatZPixmap, renderer.win.id,
			renderer.gc, uint16(width), uint16(count), int16(left), int16(top+row), 0, renderer.depth,
			uint32(len(strip)), &strip[0])
		if !renderer.checked {
			if err := renderer.win.checkRequest("put window image", cookie); err != nil {
				return err
			}
			renderer.checked = true
		}
	}
	return nil
}

// trimDeadline is when the idle window can give back its temporary pixels.
// The event loop sleeps no longer than this, once.
func (renderer *cpuWindowRenderer) trimDeadline() (time.Time, bool) {
	return renderer.lastUpload.Add(platform.IdleTrimDelay), renderer.trimDue
}

// trimIdle gives back temporary pixels. An unframed shared canvas is also
// reclaimable after the checked upload copied it to the server's drawable.
func (renderer *cpuWindowRenderer) trimIdle() {
	renderer.scene.Trim()
	if renderer.sharedCanvas == nil {
		renderer.shm.release(renderer.win)
	} else if renderer.margin == 0 && renderer.shm.discardPixels() {
		renderer.scene.DiscardPixels()
	}
	renderer.scratch, renderer.trimDue = nil, false
	platform.ReleaseIdleHeap()
}

// releaseUnmapped gives back every picture the next full present makes again,
// while the window is unmapped: the scene's canvas, the composed window and its
// corner shadows, and the packing buffer. Mapping the window again exposes it,
// and the full present that answers paints and composes everything; a present
// before then is a full one too. The label pictures stay, since drawing the
// text again costs more than keeping it.
func (renderer *cpuWindowRenderer) releaseUnmapped() {
	renderer.releaseSharedCanvas()
	renderer.scene.Release()
	if renderer.out != nil {
		renderer.out.Release()
	}
	renderer.cornerShadow = [4][]byte{}
	renderer.trimIdle()
	renderer.full = true
}

// prepareResize detaches the old view before changing the stride. When a
// small window grows past the shared-image threshold, avoid growing its Go
// buffer just to replace it with a mapping on the same frame.
func (renderer *cpuWindowRenderer) prepareResize(width, height, margin uint32) {
	renderer.unbindCanvas()
	if renderer.noSHM || uint64(width)*uint64(height) < cpuSharedImageMin/4 {
		return
	}
	if margin == 0 {
		renderer.scene.Canvas.Release()
	} else if renderer.out != nil {
		renderer.out.Release()
	}
}

func (renderer *cpuWindowRenderer) resize(width, height uint32) error {
	if width == 0 || height == 0 {
		return nil
	}
	if width == renderer.width && height == renderer.height {
		return nil
	}
	renderer.prepareResize(width, height, renderer.margin)
	renderer.width, renderer.height = width, height
	contentWidth, contentHeight := windowframe.ContentSize(width, renderer.margin), windowframe.ContentSize(height, renderer.margin)
	if int(contentWidth) != renderer.scene.Canvas.Width || int(contentHeight) != renderer.scene.Canvas.Height {
		if err := renderer.scene.Resize(int(contentWidth), int(contentHeight)); err != nil {
			return err
		}
	}
	if renderer.margin > 0 {
		if renderer.out == nil {
			renderer.out = &raster.Canvas{}
		}
		if renderer.out.Pix == nil {
			renderer.out.Width, renderer.out.Height = int(width), int(height)
		} else {
			renderer.out.Resize(int(width), int(height))
		}
	}
	renderer.full = true
	renderer.prepareSharedCanvas()
	return nil
}

func (renderer *cpuWindowRenderer) setScale(scale float32) error {
	if err := renderer.scene.SetScale(scale); err != nil {
		return err
	}
	renderer.scale = max(scale, 1)
	renderer.full = true
	return nil
}

// setFrameMargin gives the window a frame margin, or takes it away: the scene
// is resized to the content and the next present composes the whole window.
func (renderer *cpuWindowRenderer) setFrameMargin(margin uint32) error {
	if margin == renderer.margin {
		return nil
	}
	renderer.prepareResize(renderer.width, renderer.height, margin)
	renderer.margin = margin
	contentWidth, contentHeight := windowframe.ContentSize(renderer.width, margin), windowframe.ContentSize(renderer.height, margin)
	if int(contentWidth) != renderer.scene.Canvas.Width || int(contentHeight) != renderer.scene.Canvas.Height {
		if err := renderer.scene.Resize(int(contentWidth), int(contentHeight)); err != nil {
			return err
		}
	}
	switch {
	case margin == 0:
		renderer.out = nil
	case renderer.out == nil:
		renderer.out = &raster.Canvas{Width: int(renderer.width), Height: int(renderer.height)}
	}
	renderer.full = true
	return nil
}

func (renderer *cpuWindowRenderer) surfaceSize(width, height uint32) (uint32, uint32) {
	return width, height
}

func (renderer *cpuWindowRenderer) refreshText() error { return renderer.scene.RefreshText() }

func (renderer *cpuWindowRenderer) forgetSurfaceCapabilities() {}

func (renderer *cpuWindowRenderer) alpha() bool {
	return renderer.margin > 0 || renderer.win != nil && renderer.win.preview
}

func (renderer *cpuWindowRenderer) frameMargin() uint32 { return renderer.margin }

func (renderer *cpuWindowRenderer) deviceSize() (uint32, uint32) {
	return renderer.width, renderer.height
}

func (renderer *cpuWindowRenderer) firstRectangle() (render.Rectangle, bool) {
	if len(renderer.scene.Rects) == 0 {
		return render.Rectangle{}, false
	}
	return renderer.scene.Rects[0], true
}

func (renderer *cpuWindowRenderer) stats() rendererStats {
	return rendererStats{backend: "cpu", presents: renderer.presents, rebuilds: renderer.rebuilds, partials: renderer.partials}
}

func (renderer *cpuWindowRenderer) close() {
	renderer.releaseSharedCanvas()
	renderer.disableSHM()
	if renderer.scene != nil {
		renderer.scene.Close()
		renderer.scene = nil
	}
	if renderer.services != nil {
		renderer.services.close()
		renderer.services = nil
	}
	if renderer.gc != 0 && renderer.win != nil && renderer.win.api != nil && renderer.win.connection != 0 {
		renderer.win.api.freeGC(renderer.win.connection, renderer.gc)
		renderer.win.api.flush(renderer.win.connection)
		renderer.gc = 0
	}
	renderer.scratch = nil
	renderer.out = nil
	renderer.cornerShadow = [4][]byte{}
}

func scissorOfBox(box windowframe.Box) render.Scissor {
	return render.Scissor{Left: int(box.X), Top: int(box.Y), Right: int(box.X + box.Width), Bottom: int(box.Y + box.Height)}
}

func clampBox(box windowframe.Box, canvas *raster.Canvas) windowframe.Box {
	left, top := max(box.X, 0), max(box.Y, 0)
	right, bottom := min(box.X+box.Width, int32(canvas.Width)), min(box.Y+box.Height, int32(canvas.Height))
	return windowframe.Box{X: left, Y: top, Width: max(right-left, 0), Height: max(bottom-top, 0)}
}

func intersectDamage(a, b render.Scissor) render.Scissor {
	return render.Scissor{Left: max(a.Left, b.Left), Top: max(a.Top, b.Top), Right: min(a.Right, b.Right), Bottom: min(a.Bottom, b.Bottom)}
}

// presentSurround sends solid exterior strips as a single X11 fill. Never
// cover the foreground, even transiently. Check both requests after the
// image fence and repaint normally if the server rejected either.
func (r *cpuWindowRenderer) presentSurround() (bool, error) {
	w := r.win
	if r.margin != 0 || r.depth != 24 || r.sharedCanvas == nil || r.width > math.MaxInt16 || r.height > math.MaxInt16 || w.api.changeGC == nil {
		return false, nil
	}
	pixel, fg, ok := r.scene.SolidSurround()
	if !ok {
		return false, nil
	}
	var strips [4]xcbRectangle
	n := 0
	add := func(x, y, x2, y2 int) {
		if x2 > x && y2 > y {
			strips[n] = xcbRectangle{X: int16(x), Y: int16(y), Width: uint16(x2 - x), Height: uint16(y2 - y)}
			n++
		}
	}
	add(0, 0, int(r.width), fg.Top)
	add(0, fg.Bottom, int(r.width), int(r.height))
	add(0, fg.Top, fg.Left, fg.Bottom)
	add(fg.Right, fg.Top, int(r.width), fg.Bottom)
	r.scene.DiscardPixels()
	r.scene.Damage.Set(fg)
	r.scene.Paint()
	const foreground = 1 << 2
	change := w.api.changeGC(w.connection, r.gc, foreground, &pixel)
	fill := w.api.polyFillRectangle(w.connection, w.id, r.gc, uint32(n), &strips[0])
	err := r.upload(r.scene.Canvas, fg, true)
	fillErr := w.checkRequest("fill window surround", fill)
	changeErr := w.checkRequest("set window surround", change)
	if err != nil || changeErr != nil || fillErr != nil {
		r.scene.DamageAll()
		return false, err
	}
	r.presents++
	if r.full {
		r.rebuilds++
		r.full = false
	} else {
		r.partials++
	}
	w.api.flush(w.connection)
	return true, nil
}
