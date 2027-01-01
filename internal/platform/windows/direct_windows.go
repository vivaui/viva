package windows

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textmetrics"
)

// Labels are drawn with DirectWrite through Direct2D, the engine that draws the text of
// Explorer, Edge and every modern Windows application: its glyph shapes, kerning, font
// fallback, color fonts, and the user's ClearType settings (rendering mode and grid
// fitting recommended per font and size, pixel geometry, level, gamma and enhanced
// contrast). Direct2D renders into a GDI bitmap; the label texture keeps what it drew.

var d2dFactoryCreate = systemDLL("d2d1.dll").NewProc("D2D1CreateFactory")
var d2dFactoryIID = guid{0x06152247, 0x6f50, 0x465a, [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
var writeLayout1IID = guid{0x9064d822, 0x80a7, 0x465c, [8]byte{0xa9, 0x86, 0xdf, 0x65, 0xf7, 0x8b, 0x8f, 0xeb}}

// Method slots of ID2D1Factory, ID2D1RenderTarget and IDWriteTextLayout(1).
const (
	d2dFactoryCreateDCTarget = 16
	d2dCreateSolidColorBrush = 8
	d2dSetColor              = 8 // ID2D1SolidColorBrush
	d2dDrawTextLayout        = 28
	d2dSetTransform          = 30
	d2dSetTextAntialiasMode  = 34
	d2dPushAxisAlignedClip   = 45
	d2dPopAxisAlignedClip    = 46
	d2dBeginDraw             = 48
	d2dEndDraw               = 49
	d2dBindDC                = 57
	writeSetTextAlignment    = 3 // IDWriteTextFormat
	writeSetReadingDirection = 6
	writeGetLineMetrics      = 59
	writeGetMetrics          = 60
	writeGetOverhangMetrics  = 61
	writeGetClusterMetrics   = 62
	writeSetCharacterSpacing = 69
	writeSetUnderline        = 36
	writeSetStrikethrough    = 37
	writeSetTypography       = 40

	writeFactoryCreateTypography  = 16 // IDWriteFactory
	writeTypographyAddFontFeature = 3  // IDWriteTypography
)

// D2D1_TEXT_ANTIALIAS_MODE, D2D1_ALPHA_MODE and D2D1_DRAW_TEXT_OPTIONS.
const (
	d2dAntialiasDefault   = 0
	d2dAntialiasGrayscale = 2
	d2dAlphaPremultiplied = 1
	d2dAlphaIgnore        = 3
	d2dEnableColorFont    = 4
	d2dClipAliased        = 1 // D2D1_ANTIALIAS_MODE_ALIASED: a clip on whole pixels is exact
)

type d2dColor struct{ R, G, B, A float32 }
type d2dRenderTargetProperties struct {
	Type              uint32
	Format, AlphaMode uint32
	DPIX, DPIY        float32
	Usage, MinLevel   uint32
}

// directTarget is a Direct2D render target that draws into a GDI bitmap. Binding a bitmap
// and synchronizing it with the target cost more than drawing a line of text, so one
// bitmap is bound and kept (scratch), grown when a label needs more, and every label is drawn
// into the corner of it.
type directTarget struct {
	directTextCall
	textOptionsMask uint32
	target, brush   uintptr
	scratch         *textBitmap
	width, height   int                                        // of the scratch bitmap
	clip            struct{ Left, Top, Right, Bottom float32 } // the rectangle pushClip hands Direct2D, kept here so that it is not allocated
	color           d2dColor                                   // what setColor hands Direct2D, kept for the same reason
	matrix          d2dMatrix                                  // what setTransform hands Direct2D
}

// d2dMatrix is D2D1_MATRIX_3X2_F: x' = M11*x + M21*y + DX, y' = M12*x + M22*y + DY.
type d2dMatrix struct {
	M11, M12, M21, M22, DX, DY float32
}

var identityMatrix = d2dMatrix{M11: 1, M22: 1}

func newDirectTarget(factory uintptr, alphaMode uint32) (*directTarget, error) {
	// Software rendering, so that the cost and the result do not depend on a graphics
	// device; 96 dpi: label sizes are device pixels already.
	properties := d2dRenderTargetProperties{Type: 1, Format: 87, AlphaMode: alphaMode, DPIX: 96, DPIY: 96}
	var target uintptr
	if err := hresult(comCall2(factory, d2dFactoryCreateDCTarget, uintptr(unsafe.Pointer(&properties)), uintptr(unsafe.Pointer(&target)))); err != nil {
		return nil, fmt.Errorf("windows: create Direct2D target: %w", err)
	}
	white := d2dColor{R: 1, G: 1, B: 1, A: 1}
	options := ^uint32(0)
	// Downlevel Direct2D rejects ENABLE_COLOR_FONT at EndDraw.
	if !nativeWindowsRelease().supportsColorFonts() {
		options &^= d2dEnableColorFont
	}
	direct := &directTarget{target: target, textOptionsMask: options}
	if err := hresult(comCall3(target, d2dCreateSolidColorBrush, uintptr(unsafe.Pointer(&white)), 0, uintptr(unsafe.Pointer(&direct.brush)))); err != nil {
		direct.close()
		return nil, fmt.Errorf("windows: create Direct2D brush: %w", err)
	}
	direct.initTextCall()
	return direct, nil
}

func (target *directTarget) close() {
	release(&target.brush)
	release(&target.target)
	if target.scratch != nil {
		target.scratch.close()
		target.scratch = nil
	}
}

// bind makes the top left width by height pixels of a bitmap the target draws into, growing
// the scratch bitmap when it is too small, and returns it.
func (target *directTarget) bind(width, height int) (*textBitmap, error) {
	if target.scratch == nil || width > target.width || height > target.height {
		grown, err := newTextBitmap(max(width, target.width, 256), max(height, target.height, 32))
		if err != nil {
			return nil, err
		}
		bounds := rect{Right: int32(grown.Width), Bottom: int32(grown.Height)}
		if err := hresult(comCall2(target.target, d2dBindDC, grown.dc, uintptr(unsafe.Pointer(&bounds)))); err != nil {
			grown.close()
			return nil, fmt.Errorf("windows: bind Direct2D target: %w", err)
		}
		if target.scratch != nil {
			target.scratch.close()
		}
		target.scratch, target.width, target.height = grown, grown.Width, grown.Height
	}
	return target.scratch, nil
}

// begin sets the color and the antialiasing mode and starts drawing. The scratch bitmap
// holds the background: Direct2D draws over it.
func (target *directTarget) begin(foreground d2dColor, mode uint32) {
	target.setColor(foreground)
	comCall1(target.target, d2dSetTextAntialiasMode, uintptr(mode))
	comCall0(target.target, d2dBeginDraw)
}

func (target *directTarget) setColor(color d2dColor) {
	target.color = color
	comCall1(target.brush, d2dSetColor, uintptr(unsafe.Pointer(&target.color)))
}

func (target *directTarget) setTransform(matrix d2dMatrix) {
	target.matrix = matrix
	comCall1(target.target, d2dSetTransform, uintptr(unsafe.Pointer(&target.matrix)))
}

// pushClip limits what is drawn to the device columns [left, right) of a label height rows
// high, until popClip. The rectangle is in the target's transform, so push it before setting one.
func (target *directTarget) pushClip(left, right, height int) {
	target.clip.Left, target.clip.Top, target.clip.Right, target.clip.Bottom = float32(left), 0, float32(right), float32(height)
	comCall2(target.target, d2dPushAxisAlignedClip, uintptr(unsafe.Pointer(&target.clip)), d2dClipAliased)
}

func (target *directTarget) popClip() {
	comCall0(target.target, d2dPopAxisAlignedClip)
}

func (target *directTarget) draw(x, y float32, layout uintptr, options uint32) {
	target.drawTextLayout(x, y, layout, options&target.textOptionsMask)
}

func (target *directTarget) end() error {
	if err := hresult(comCall2(target.target, d2dEndDraw, 0, 0)); err != nil {
		return fmt.Errorf("windows: end Direct2D drawing: %w", err)
	}
	return nil
}

// directRasterizer draws labels with DirectWrite. It is not safe for concurrent use.
type directRasterizer struct {
	// services is the process's DirectWrite factory, shared with the text engine.
	services    *textServices
	engine      *textEngine
	factory     uintptr
	opaque      *directTarget // alpha ignored: ClearType is allowed
	translucent *directTarget // premultiplied alpha: color glyphs, grayscale
	// batchOpaque and batchTranslucent draw a frame's changed labels in one
	// Direct2D session each. They keep their own bitmaps, so a batch never grows
	// the scratch the grid path draws one row at a time.
	batchOpaque      *directTarget
	batchTranslucent *directTarget
	spacing          func(this uintptr, leading, trailing, minimum float32, span uint64) uintptr
	output           []byte // the pixels of the last label, reused
	pieces           []gridPiece
	spans            []colorSpan // the colors of the last ClearType grid label, valid until the next call
	fallbacks        []faceFallback
	owner            platform.GridOwner // which run owns which column of a grid label
	ink              []platform.GridInk // how far each run's glyphs reach past its cells
	inkCache         map[inkKey]platform.GridInk
	formats          map[gridFormatKey]uintptr
	shaped           map[gridLayoutKey]*gridLayout
	shapedBytes      int
	typography       uintptr            // IDWriteTypography of one glyph per cell; see cellTypography
	gdi              *gdiGridRasterizer // the GDI face of fixed-pitch runs, made on first use
	directOnly       bool               // draw fixed-pitch runs with DirectWrite alone; tests compare the two
}

func newDirectRasterizer() (*directRasterizer, error) {
	engine, err := theTextEngine()
	if err != nil {
		return nil, err
	}
	rasterizer := &directRasterizer{engine: engine, services: &engine.services}
	options := struct{ Level uint32 }{}
	status, _, _ := d2dFactoryCreate.Call(1, uintptr(unsafe.Pointer(&d2dFactoryIID)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&rasterizer.factory)))
	if err := hresult(status); err != nil {
		return nil, fmt.Errorf("windows: create Direct2D factory: %w", err)
	}
	if rasterizer.opaque, err = newDirectTarget(rasterizer.factory, d2dAlphaIgnore); err == nil {
		rasterizer.translucent, err = newDirectTarget(rasterizer.factory, d2dAlphaPremultiplied)
	}
	if err != nil {
		rasterizer.close()
		return nil, err
	}
	return rasterizer, nil
}

func (rasterizer *directRasterizer) close() {
	if rasterizer.opaque != nil {
		rasterizer.opaque.close()
	}
	if rasterizer.translucent != nil {
		rasterizer.translucent.close()
	}
	if rasterizer.batchOpaque != nil {
		rasterizer.batchOpaque.close()
		rasterizer.batchOpaque = nil
	}
	if rasterizer.batchTranslucent != nil {
		rasterizer.batchTranslucent.close()
		rasterizer.batchTranslucent = nil
	}
	if rasterizer.gdi != nil {
		rasterizer.gdi.close()
		rasterizer.gdi = nil
	}
	rasterizer.releaseGridCache()
	rasterizer.releaseFontFallbacks()
	release(&rasterizer.factory)
}

// textBitmap is a 32-bit GDI bitmap selected into a device context, which Direct2D
// draws into and the label texture is read from.
type textBitmap struct {
	dc, bitmap, previous uintptr
	Width, Height        int
	Pixels               []byte
}

func newTextBitmap(width, height int) (*textBitmap, error) {
	dc, _, dcErr := createCompatibleDC.Call(0)
	if dc == 0 {
		return nil, fmt.Errorf("windows: create text device context: %w", dcErr)
	}
	info := bitmapInfo{Header: bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(width), Height: -int32(height), Planes: 1, Bits: 32}}
	var bits unsafe.Pointer
	bitmap, _, bitmapErr := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		deleteDC.Call(dc)
		return nil, fmt.Errorf("windows: create text bitmap: %w", bitmapErr)
	}
	previous, _, selectErr := selectObject.Call(dc, bitmap)
	if previous == 0 || previous == ^uintptr(0) {
		deleteObject.Call(bitmap)
		deleteDC.Call(dc)
		return nil, fmt.Errorf("windows: select text bitmap: %w", selectErr)
	}
	return &textBitmap{dc: dc, bitmap: bitmap, previous: previous, Width: width, Height: height, Pixels: unsafe.Slice((*byte)(bits), width*height*4)}, nil
}

func (bitmap *textBitmap) close() {
	selectObject.Call(bitmap.dc, bitmap.previous)
	deleteObject.Call(bitmap.bitmap)
	deleteDC.Call(bitmap.dc)
}

// rasterize draws the label's words into a width by height bitmap and returns its pixels,
// which stay valid until the next call. With lcd the pixels are the per-channel coverage of
// ClearType text (red, green and blue in the texture's channels, alpha their luminance), to be
// blended with the label color per channel (textMode 1); otherwise premultiplied BGRA in the
// label's color. skip is the whole device columns of the line left of the bitmap, for a line
// whose clip cuts that much of its start; the text is drawn that many columns left, so the
// bitmap holds only the visible part.
func (rasterizer *directRasterizer) rasterize(label platform.TextLabel, scale float32, width, height int, allowLCD bool, skip int) (pixels []byte, lcd bool, err error) {
	if cap(rasterizer.output) < width*height*4 {
		rasterizer.output = make([]byte, width*height*4)
	}
	pixels = rasterizer.output[:width*height*4]
	clear(pixels)
	if label.Value == "" {
		return pixels, false, nil
	}
	size := label.FontSize * scale
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return nil, false, fmt.Errorf("windows: invalid label font size")
	}
	rasterizer.spans = rasterizer.spans[:0]
	if label.Color.Alpha <= 0 && len(label.Runs) == 0 {
		return pixels, false, nil
	}
	lcd = allowLCD && !platform.ColorGlyphs(label.Value)
	switch {
	case !label.Mono && len(label.Runs) == 0:
		baseline := float32(platform.TextBaseline(label, height, scale))
		// The line is the one layout used for its width, at the device size.
		err = rasterizer.engine.drawFace(label.Value, size, label.Weight, label.Italic, label.TabularNums, label.Face, func(line *shapedLine) error {
			return rasterizer.wholeLine(pixels, line, label, width, height, baseline, lcd, skip)
		})
	case lcd:
		err = rasterizer.gridLCD(pixels, label, scale, width, height, skip)
	default:
		err = rasterizer.grid(pixels, label, scale, width, height, skip)
	}
	if err == nil && rasterizer.engine.thicken.Load() {
		platform.ThickenCoverage(pixels, lcd, &label)
	}
	if err != nil {
		return nil, false, err
	}
	return pixels, lcd, nil
}

// wholeLine draws one shaped line into pixels, as one piece: with grayscale color glyphs,
// or as the per-channel coverage of ClearType text. skip is the device columns shifted off
// the left, for a bitmap that holds only the part of the line its clip shows.
func (rasterizer *directRasterizer) wholeLine(pixels []byte, line *shapedLine, label platform.TextLabel, width, height int, baseline float32, lcd bool, skip int) error {
	if !lcd {
		foreground := d2dColor{R: float32(label.Color.Red), G: float32(label.Color.Green), B: float32(label.Color.Blue), A: float32(label.Color.Alpha)}
		scratch, err := rasterizer.pass(rasterizer.translucent, line, width, height, baseline, d2dColor{}, foreground, d2dAntialiasGrayscale, d2dEnableColorFont, skip)
		if err != nil {
			return err
		}
		for row := 0; row < height; row++ {
			copy(pixels[row*width*4:(row+1)*width*4], scratch.Pixels[row*scratch.Width*4:row*scratch.Width*4+width*4])
		}
		return nil
	}
	// The coverage of ClearType text does not depend on the color of the text but on the
	// brightness of each of its channels: Direct2D thins light text and thickens dark text
	// (gamma and enhanced contrast). Light text is drawn white on black and dark text black on
	// white, and the coverage of a channel is read from the drawing made for its brightness.
	// Text of one brightness (gray text, nearly all text) takes one drawing.
	var light [3]bool // blue, green, red: the order of the bitmap
	var anyLight, anyDark bool
	for channel, value := range [3]float64{label.Color.Blue, label.Color.Green, label.Color.Red} {
		light[channel] = value > 0.5
		anyLight, anyDark = anyLight || light[channel], anyDark || !light[channel]
	}
	for _, drawLight := range [2]bool{true, false} {
		if drawLight && !anyLight || !drawLight && !anyDark {
			continue
		}
		background, foreground := d2dColor{A: 1}, d2dColor{R: 1, G: 1, B: 1, A: 1}
		if !drawLight {
			background, foreground = foreground, background
		}
		scratch, err := rasterizer.pass(rasterizer.opaque, line, width, height, baseline, background, foreground, d2dAntialiasDefault, 0, skip)
		if err != nil {
			return err
		}
		if anyLight && anyDark {
			coverageOfChannels(pixels, scratch, width, height, drawLight, light)
		} else {
			coverageOfPixels(pixels, scratch, width, height, drawLight)
		}
	}
	if anyLight && anyDark {
		for index := 0; index+3 < len(pixels); index += 4 {
			pixels[index+3] = luminance(pixels[index+2], pixels[index+1], pixels[index])
		}
	}
	return nil
}

// pass draws the shaped line on the target's scratch bitmap, filled with background, and returns it.
func (rasterizer *directRasterizer) pass(target *directTarget, line *shapedLine, width, height int, baseline float32, background, foreground d2dColor, mode, options uint32, skip int) (*textBitmap, error) {
	scratch, err := target.bind(width, height)
	if err != nil {
		return nil, err
	}
	fill(scratch, width, height, background)
	target.begin(foreground, mode)
	// The glyphs start at the layout's left edge (0 but for a layout whose text is aligned
	// away from it), less the whole columns before the clip, with the baseline of the line
	// on row baseline.
	target.draw(-line.left-float32(skip), baseline-line.ascent, line.layout, options)
	if err := target.end(); err != nil {
		return nil, err
	}
	return scratch, nil
}

// batchTarget returns the target that draws a frame's changed proportional
// labels in one session, making it on first use.
func (rasterizer *directRasterizer) batchTarget(translucent bool) (*directTarget, error) {
	slot, mode := &rasterizer.batchOpaque, uint32(d2dAlphaIgnore)
	if translucent {
		slot, mode = &rasterizer.batchTranslucent, d2dAlphaPremultiplied
	}
	if *slot == nil {
		target, err := newDirectTarget(rasterizer.factory, mode)
		if err != nil {
			return nil, err
		}
		*slot = target
	}
	return *slot, nil
}

// pushClipRect limits what is drawn to a rectangle of the target, until popClip.
// A batch draws many labels into one bitmap, so each label is cut to its own
// rectangle instead of to the bitmap's corner.
func (target *directTarget) pushClipRect(left, top, right, bottom int) {
	target.clip.Left, target.clip.Top, target.clip.Right, target.clip.Bottom = float32(left), float32(top), float32(right), float32(bottom)
	comCall2(target.target, d2dPushAxisAlignedClip, uintptr(unsafe.Pointer(&target.clip)), d2dClipAliased)
}

// fill sets the top left width by height pixels of the bitmap to color.
func fill(bitmap *textBitmap, width, height int, color d2dColor) {
	fillIn(bitmap, 0, 0, width, height, color)
}

// fillIn sets the width by height pixels of the bitmap at x, y to color.
func fillIn(bitmap *textBitmap, x, y, width, height int, color d2dColor) {
	value := [4]byte{byte(color.B*255 + 0.5), byte(color.G*255 + 0.5), byte(color.R*255 + 0.5), byte(color.A*255 + 0.5)}
	for row := 0; row < height; row++ {
		start := (y+row)*bitmap.Width*4 + x*4
		line := bitmap.Pixels[start : start+width*4]
		for index := 0; index+3 < len(line); index += 4 {
			copy(line[index:index+4], value[:])
		}
	}
}

// luminance is the alpha a pixel of per-channel coverage has.
func luminance(red, green, blue byte) byte {
	return byte((uint32(red)*77 + uint32(green)*151 + uint32(blue)*28 + 128) >> 8)
}

// coverageOfPixels takes the coverage of all channels, and the alpha, from what Direct2D drew
// on an opaque background: white text on black is the coverage itself, black text on white its
// complement.
func coverageOfPixels(pixels []byte, bitmap *textBitmap, width, height int, drawnLight bool) {
	coverageOfPixelsIn(pixels, bitmap, 0, 0, width, height, drawnLight)
}

// coverageOfPixelsIn is coverageOfPixels for the width by height rectangle at x, y.
func coverageOfPixelsIn(pixels []byte, bitmap *textBitmap, x, y, width, height int, drawnLight bool) {
	var flip byte
	if !drawnLight {
		flip = 255
	}
	for row := 0; row < height; row++ {
		start := (y+row)*bitmap.Width*4 + x*4
		source := bitmap.Pixels[start : start+width*4]
		out := pixels[row*width*4 : (row+1)*width*4]
		for index := 0; index+3 < len(out); index += 4 {
			blue, green, red := source[index]^flip, source[index+1]^flip, source[index+2]^flip
			out[index], out[index+1], out[index+2], out[index+3] = blue, green, red, luminance(red, green, blue)
		}
	}
}

// copyPixelsIn copies the width by height rectangle at x, y of the bitmap into
// pixels, row by row, for the grayscale labels a batch draws into one bitmap.
func copyPixelsIn(pixels []byte, bitmap *textBitmap, x, y, width, height int) {
	for row := 0; row < height; row++ {
		start := (y+row)*bitmap.Width*4 + x*4
		copy(pixels[row*width*4:(row+1)*width*4], bitmap.Pixels[start:start+width*4])
	}
}

// coverageOfChannels takes the coverage of the channels (blue, green, red) whose brightness
// the drawing is for.
func coverageOfChannels(pixels []byte, bitmap *textBitmap, width, height int, drawnLight bool, channelLight [3]bool) {
	var flip byte
	if !drawnLight {
		flip = 255
	}
	for row := 0; row < height; row++ {
		source := bitmap.Pixels[row*bitmap.Width*4:]
		out := pixels[row*width*4 : (row+1)*width*4]
		for index := 0; index+3 < len(out); index += 4 {
			for channel := 0; channel < 3; channel++ {
				if channelLight[channel] == drawnLight {
					out[index+channel] = source[index+channel] ^ flip
				}
			}
		}
	}
}

// grid draws a fixed-pitch label into pixels: a terminal line, whose runs have a color, a
// weight and decorations of their own, each character on its cell of the grid (Viva's, not the
// font's), or the whole value of a monospaced label. Colors are applied as the text is drawn
// (premultiplied BGRA, grayscale antialiasing), so a line is one texture however many colors it holds.
// skip is the device columns of the line left of the texture, for a line wider than a texture holds.
func (rasterizer *directRasterizer) grid(pixels []byte, label platform.TextLabel, scale float32, width, height, skip int) error {
	family := monoFamily(label.MonoFace)
	fallback := rasterizer.fontFallback(label.MonoFace)
	size := label.FontSize * scale
	pitch := label.CellWidth * scale
	baseline := float32(platform.TextBaseline(label, height, scale))
	target := rasterizer.translucent
	scratch, err := target.bind(width, height)
	if err != nil {
		return err
	}
	fill(scratch, width, height, d2dColor{})
	target.begin(d2dColor{A: 1}, d2dAntialiasGrayscale)
	var drawErr error
	for _, piece := range rasterizer.gridPieces(label, pitch, skip) {
		target.setColor(piece.color)
		if err := rasterizer.drawRun(target, family, fallback, size, piece.weight, piece.run, piece.text, piece.left, piece.span, pitch, baseline, pieceClip{}); err != nil && drawErr == nil {
			drawErr = err
		}
	}
	if err := target.end(); err != nil && drawErr == nil {
		drawErr = err
	}
	if drawErr != nil {
		return drawErr
	}
	for row := 0; row < height; row++ {
		copy(pixels[row*width*4:(row+1)*width*4], scratch.Pixels[row*scratch.Width*4:row*scratch.Width*4+width*4])
	}
	return nil
}

// drawRun draws a run of a grid line starting at left: printable ASCII characters advance by
// exactly the pitch of the grid, a single wider character is centered on its cells, and
// the run's decorations are DirectWrite's own.
func (rasterizer *directRasterizer) drawRun(target *directTarget, family string, fallback uintptr, size, weight float32, run gfx.TextRun, piece string, left, span, pitch, baseline float32, clip pieceClip) error {
	return rasterizer.drawRunAt(target, family, fallback, size, weight, run, piece, left, span, pitch, baseline, clip, 0, 0)
}

func (rasterizer *directRasterizer) drawRunAt(target *directTarget, family string, fallback uintptr, size, weight float32, run gfx.TextRun, piece string, left, span, pitch, baseline float32, clip pieceClip, offsetX, offsetY int) error {
	slant := run.Italic && run.Ligatures && textmetrics.Bidirectional(piece)
	formatKey, format, err := rasterizer.gridFormat(family, size, weight, run.Italic && !slant, fallback)
	if err != nil {
		return err
	}
	shaped, err := rasterizer.gridShaped(formatKey, format, piece, run, span, pitch)
	if err != nil {
		return err
	}
	x := float32(offsetX) + left
	transformed := false
	if clip.height > 0 {
		// In device columns, before any transform of the run is set.
		if offsetX == 0 && offsetY == 0 {
			target.pushClip(clip.columns.From, clip.columns.To, clip.height)
		} else {
			target.pushClipRect(offsetX+clip.columns.From, offsetY, offsetX+clip.columns.To, offsetY+clip.height)
		}
		defer target.popClip()
	}
	switch {
	case run.Ligatures && pitch > 0:
		// Shape the run as one line and scale it into its cell span. SetTransform
		// is the only way to fit a substituted glyph that is not an exact
		// multiple of the cell width; it also disables ClearType, which is why
		// it is used only when the widths differ.
		// Terminal padding occupies cells too. Width excludes trailing spaces
		// and would stretch a short command across its following blank cells.
		x -= shaped.fittedOrigin()
		fit, shear := float32(1), float32(0)
		if shaped.metrics.WidthTrailing > 0 && span > 0 {
			fit = span / shaped.metrics.WidthTrailing
		}
		if slant {
			// Keep the measured layout and slant its ink about the baseline.
			shear = -0.2 * fit
		}
		transformed = fit != 1 || shear != 0
		if transformed {
			base := float32(offsetY) + baseline
			target.setTransform(d2dMatrix{M11: fit, M21: shear, M22: 1, DX: (float32(offsetX)+left)*(1-fit) - base*shear})
		}
	case run.Cells > 0 && isSingleCharacter(piece):
		x = float32(offsetX) + left + (span-shaped.metrics.Width)/2
	}
	target.draw(x, float32(offsetY)+baseline-shaped.line.Baseline, shaped.layout, d2dEnableColorFont)
	if transformed {
		target.setTransform(identityMatrix)
	}
	return nil
}
