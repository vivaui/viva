package windows

import (
	"fmt"
	"math"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

var writeFactory = systemDLL("dwrite.dll").NewProc("DWriteCreateFactory")
var writeIID = guid{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
var graphics = systemDLL("gdi32.dll")
var createCompatibleDC = graphics.NewProc("CreateCompatibleDC")
var deleteDC = graphics.NewProc("DeleteDC")
var createDIBSection = graphics.NewProc("CreateDIBSection")
var selectObject = graphics.NewProc("SelectObject")
var deleteObject = graphics.NewProc("DeleteObject")

type textServices struct {
	write        uintptr
	createFormat func(uintptr, *uint16, uintptr, uint32, uint32, uint32, float32, *uint16, *uintptr) uintptr
	createLayout func(uintptr, *uint16, uint32, uintptr, float32, float32, *uintptr) uintptr
	// mainWeight and boldWeight are the weights the interface's proportional text is
	// drawn at: main for regular and medium text, bold for semibold and bold. A zero
	// keeps DirectWrite's own weight for that band (400 and 700). The engine sets them
	// (SetFontWeights); the rasterizer shares this struct, so both draw the same.
	mainWeight, boldWeight uint32
	// monoMainWeight and monoBoldWeight are the same for the fixed-pitch text — a
	// terminal's face — whose weights the application names apart from the interface's
	// (SetMonoWeights). They also choose the cell the terminal is laid out on.
	monoMainWeight, monoBoldWeight uint32
	// language is the BCP 47 tag the text formats are made with, "" for the user's
	// own locale. DirectWrite uses the format's locale for its font fallback and
	// language-specific shaping, so a Traditional Chinese label takes a Traditional
	// Chinese fallback font whatever the system locale is. Set by SetTextLanguage.
	language string
}
type labelTexture struct {
	label         platform.TextLabel
	picture       *labelPicture
	runs          []gfx.TextRun // the label's own copy of its runs
	texture, view uintptr
	scale         float32
	// width and height are the texture's size in device pixels.
	width, height int
	// skip is the device columns of the label's full texture that start before its
	// clip and so are not rasterized.
	skip int
	// lcd is set when the texture holds the per-channel coverage of ClearType text, to
	// be blended with the label's color (textMode 1), not premultiplied color.
	lcd bool
	// stale is set when the label's content changed since its texture was drawn. The
	// texture is kept: the next draw rewrites its pixels in place when the size is
	// unchanged, instead of destroying it and making another, which leaves the
	// graphics driver holding the destroyed ones (a scrolling terminal changes
	// every row each line).
	stale bool
	// spans are the columns of an lcd grid label's texture that are text of one color;
	// empty for a label that is all in label.Color.
	spans []colorSpan
}
type bitmapInfoHeader struct {
	Size               uint32
	Width, Height      int32
	Planes, Bits       uint16
	Compression, Image uint32
	XPels, YPels       int32
	Colors, Important  uint32
}
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}
type lineMetrics struct {
	Length, Trailing, Newline uint32
	Height, Baseline          float32
	Trimmed                   int32
}
type textMetrics struct {
	Left, Top, Width, WidthTrailing, Height, LayoutWidth, LayoutHeight float32
	Depth, Lines                                                       uint32
}

// monoFamily is the family a face draws in first. The families that draw what it
// lacks are the face's font fallback (see directRasterizer.fontFallback); the cell is
// always measured in this one.
func monoFamily(face gfx.MonoFace) string {
	if name := gfx.MonoFamilyName(face); name != "" {
		return name
	}
	if gfx.MonoIsClassic(face) {
		return "Courier New"
	}
	return "Consolas"
}

func (services *textServices) initializeWrite() error {
	if services.write != 0 {
		return nil
	}
	status, _, _ := writeFactory.Call(0, uintptr(unsafe.Pointer(&writeIID)), uintptr(unsafe.Pointer(&services.write)))
	if err := hresult(status); err != nil {
		return err
	}
	purego.RegisterFunc(&services.createFormat, vtable(services.write, 15))
	purego.RegisterFunc(&services.createLayout, vtable(services.write, 18))
	return nil
}
func (services *textServices) format(size, weight float32) (uintptr, error) {
	return services.formatFamily("Segoe UI", size, weight)
}
func (services *textServices) formatFamily(name string, size, weight float32) (uintptr, error) {
	return services.formatStyle(name, size, weight, false)
}

// formatStyle is a DirectWrite text format of a family at a Viva weight, in italics or not.
func (services *textServices) formatStyle(name string, size, weight float32, italic bool) (uintptr, error) {
	return services.formatWeight(name, size, nativeFontWeight(weight), italic)
}

// formatInterface is formatStyle for the interface's proportional text: the weight is
// the application's main or bold weight where it named one for that text's band.
func (services *textServices) formatInterface(name string, size, weight float32, italic bool) (uintptr, error) {
	return services.formatWeight(name, size, services.interfaceWeight(weight), italic)
}

// formatMono is formatStyle for fixed-pitch text — a terminal's face — drawn at the
// weights the application chose for it.
func (services *textServices) formatMono(name string, size, weight float32, italic bool) (uintptr, error) {
	return services.formatWeight(name, size, services.monoWeight(weight), italic)
}

// formatWeight is a DirectWrite text format of a family at a DirectWrite weight.
func (services *textServices) formatWeight(name string, size float32, weight uint32, italic bool) (uintptr, error) {
	family, _ := syscall.UTF16PtrFromString(name)
	var format uintptr
	style := uint32(0) // DWRITE_FONT_STYLE_NORMAL
	if italic {
		style = 2 // DWRITE_FONT_STYLE_ITALIC
	}
	// The collection the application's fonts joined, or the system's when it registered none.
	customFonts.RLock()
	defer customFonts.RUnlock()
	locale, _ := syscall.UTF16PtrFromString(services.language)
	status := services.createFormat(services.write, family, customFonts.collection, weight, style, 5, size, locale, &format)
	return format, hresult(status)
}

// interfaceWeight is the DirectWrite weight text at a Viva weight is drawn at: the
// application's main weight for regular and medium text, its bold weight for semibold
// and bold, and nativeFontWeight's own answer for either band the application did not name.
func (services *textServices) interfaceWeight(weight float32) uint32 {
	return services.chosenWeight(weight, services.mainWeight, services.boldWeight)
}

// monoWeight is interfaceWeight for the fixed-pitch text, whose weights the
// application names apart from the interface's.
func (services *textServices) monoWeight(weight float32) uint32 {
	return services.chosenWeight(weight, services.monoMainWeight, services.monoBoldWeight)
}

// chosenWeight is the weight a Viva weight is drawn at under a main and a bold
// choice: main for regular and medium text, bold for semibold and bold, and
// nativeFontWeight's own answer for a band the application did not name.
func (services *textServices) chosenWeight(weight float32, main, bold uint32) uint32 {
	native := nativeFontWeight(weight)
	switch {
	case native <= 500 && main != 0:
		return main
	case native >= 600 && bold != 0:
		return bold
	}
	return native
}

// nativeFontWeight is the DirectWrite weight of a Viva weight: light, regular, medium, semibold and
// bold are the faces Segoe UI has. A font without one of them, such as Consolas, which has
// regular and bold only, is drawn with the face DirectWrite finds nearest.
func nativeFontWeight(weight float32) uint32 {
	switch {
	case weight >= 0.35:
		return 700
	case weight >= 0.20:
		return 600
	case weight >= 0.10:
		return 500
	case weight <= -0.2:
		return 300
	default:
		return 400
	}
}
func (services *textServices) close() {
	release(&services.write)
	services.createFormat = nil
	services.createLayout = nil
}
func (label *labelTexture) close() {
	label.dropTexture()
	label.label = platform.TextLabel{}
	label.runs = label.runs[:0]
	label.scale = 0
	label.width, label.height = 0, 0
	label.skip = 0
	label.lcd = false
	label.stale = false
	label.spans = label.spans[:0]
}

// dropTexture gives the label's texture back, keeping what the label is.
func (label *labelTexture) dropTexture() {
	if label.picture != nil {
		label.picture.release()
		label.picture = nil
		label.view, label.texture = 0, 0
	} else {
		release(&label.view)
		release(&label.texture)
	}
	label.width, label.height, label.skip = 0, 0, 0
	label.stale = false
}

// quad is where the label's texture is drawn, in logical pixels: its top left and its size
// are whole device pixels, so every texel lands on one pixel and the sampler blends none
// with its neighbour. At a fractional display scale the label's logical bounds are
// usually between pixels, and drawing there blurs ClearType text. Text takes the texture's
// own size; an image takes the device pixels its logical bounds cover.
func (label *labelTexture) quad(scale float32) [4]float32 {
	l := label.label
	x, y := label.pixelOrigin(scale)
	width, height := label.width, label.height
	if label.picture != nil {
		x += label.picture.x
		y += label.picture.y
		width, height = label.picture.width, label.picture.height
	}
	if len(l.Bitmap) > 0 {
		width, height = platform.DeviceExtent(l.X, l.Width, scale), platform.DeviceExtent(l.Y, l.Height, scale)
	}
	return [4]float32{float32(x+label.skip) / scale, float32(y) / scale, float32(width) / scale, float32(height) / scale}
}

// pixelOrigin is the device pixel the label's texture starts at.
func (label *labelTexture) pixelOrigin(scale float32) (x, y int) {
	l := label.label
	if len(l.Bitmap) > 0 {
		return platform.DevicePosition(l.X, 0, scale), platform.DevicePosition(l.Y, 0, scale)
	}
	return platform.DevicePosition(l.X, l.OriginX, scale), platform.DevicePosition(l.Y, l.OriginY, scale)
}

// window is the part of the label's full texture that is rasterized, in device pixels:
// the columns from skip to skip+width. viewport is the width of the target in device
// pixels, or 0 when the caller has none. A clipped line rasterizes only inside its
// clip, so a long scrolled single-line field costs the visible width, not the whole
// line. A line of any kind wider than a texture holds, such as a log line of thousands
// of characters, rasterizes around the part of it the viewport and its clip show, and
// keeps its texture while a scroll stays inside it (platform.WideTextLabelWindow). The
// text does not move: the skip is a whole number of device columns, so every glyph
// texel keeps the phase it has when the whole texture is drawn. Other labels that are
// not clipped, and grid lines, keep their whole texture, and images always do. ok is
// false when nothing is drawn: none of the label can be seen, or it is too tall for
// any texture.
func (label *labelTexture) window(scale float32, viewport int) (skip, width int, ok bool) {
	// DirectWrite color glyphs carry their own ink. A hidden plain label must
	// skip them as well; bitmaps and grid runs have independent colors.
	if label.label.Color.Alpha <= 0 && len(label.label.Bitmap) == 0 && len(label.label.Runs) == 0 {
		return 0, 0, false
	}
	scale = platform.LabelRasterScale(&label.label, scale)
	full := int(math.Ceil(float64(label.label.Width * scale)))
	if label.label.Mono && len(label.label.Runs) > 0 {
		full = min(full, gridInkWidth(label.label.Runs, label.label.CellWidth, scale))
	}
	if len(label.label.Bitmap) > 0 {
		return 0, full, full > 0
	}
	// Every frame asks this of every label, so one a texture holds pays only this test.
	if height := int(math.Ceil(float64(label.label.Height * scale))); !platform.LabelTextureFits(full, height) {
		haveSkip, haveWidth := 0, 0
		if label.view != 0 && label.scale == scale {
			haveSkip, haveWidth = label.skip, label.width
		}
		if skip, width, wide, ok := platform.WideTextLabelWindow(label.label, scale, full, height, viewport, haveSkip, haveWidth); wide {
			return skip, width, ok
		}
	}
	if !label.label.Clipped || label.label.HasQuad || label.label.Mono || len(label.label.Runs) > 0 {
		return 0, full, full > 0
	}
	x, _ := label.pixelOrigin(scale)
	left := max(int64(math.Floor(float64(label.label.Clip.X*scale))), 0)
	right := min(int64(math.Ceil(float64((label.label.Clip.X+label.label.Clip.Width)*scale))), int64(x)+int64(full))
	return platform.LabelWindow(x, full, int(left), int(right))
}

// gridInkColumnsStep is the granularity, in cells, of the part of a grid line's
// width that gets a texture. A line being typed grows a cell at a time; sizing
// the texture in steps keeps it from being made again for every key.
const gridInkColumnsStep = 16

// gridInkWidth is the device width of the part of a fixed-pitch line that can
// hold ink: up to the end of its last run, rounded up to a whole step of cells
// plus one more for a glyph that overhangs its cell. A terminal row of a dozen
// characters in a window two hundred cells wide is a few dozen cells of texture,
// not two hundred. It is never wider than the label.
func gridInkWidth(runs []gfx.TextRun, cellWidth, scale float32) int {
	end := int32(0)
	for _, run := range runs {
		end = max(end, run.Column+run.Cells)
	}
	if cellWidth <= 0 || scale <= 0 {
		return math.MaxInt32
	}
	cells := (int(end)+gridInkColumnsStep-1)/gridInkColumnsStep*gridInkColumnsStep + 1
	return int(math.Ceil(float64(cellWidth) * float64(scale) * float64(cells)))
}

func (label *labelTexture) update(next platform.TextLabel) {
	if labelContentChanged(label.label, next) || label.label.HasQuad != next.HasQuad || (next.HasQuad && label.label.Width != next.Width) {
		label.stale = true
	}
	// The runs belong to the caller's frame; keep a copy for the next comparison.
	label.runs = append(label.runs[:0], next.Runs...)
	label.label = next
	label.label.Runs = label.runs
}

func labelContentChanged(previous, next platform.TextLabel) bool {
	if previous.TextureID != next.TextureID || previous.TextureHandle != next.TextureHandle ||
		previous.TextureWidth != next.TextureWidth || previous.TextureHeight != next.TextureHeight ||
		previous.TextureVersion != next.TextureVersion {
		return true
	}
	isBitmap := len(previous.Bitmap) > 0 || len(next.Bitmap) > 0
	return previous.Value != next.Value || (!isBitmap && previous.Height != next.Height) || previous.FontSize != next.FontSize || previous.Weight != next.Weight || previous.Italic != next.Italic || previous.TabularNums != next.TabularNums || previous.Face != next.Face || previous.Color != next.Color || previous.FontGeneration != next.FontGeneration ||
		previous.Mono != next.Mono || previous.MonoFace != next.MonoFace || previous.CellWidth != next.CellWidth || !sameRuns(previous.Runs, next.Runs) ||
		previous.Baseline != next.Baseline ||
		previous.BitmapID != next.BitmapID || previous.BitmapVersion != next.BitmapVersion || previous.BitmapWidth != next.BitmapWidth ||
		previous.BitmapHeight != next.BitmapHeight || previous.BitmapStride != next.BitmapStride || !sameBitmapStorage(previous.Bitmap, next.Bitmap)
}

func sameBitmapStorage(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	return len(left) == 0 || &left[0] == &right[0]
}

func sameRuns(left, right []gfx.TextRun) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// needsRaster reports whether the label's texture must be drawn again before it is
// composited from the window skip to skip+width: it has none, what it shows or its
// scale changed, its window moved, the picture it shares no longer matches, or an
// image's texture no longer suits the size it is drawn at.
func (renderer *renderer) needsRaster(label *labelTexture, scale float32, skip, width int) bool {
	if label.view == 0 || label.stale || label.scale != scale {
		return true
	}
	if len(label.label.Bitmap) > 0 {
		return platform.BitmapTextureStale(label.label, scale, label.width, label.height)
	}
	if label.picture != nil && label.picture.complete && skip == 0 && width >= label.picture.x+label.picture.width {
		return renderer.pictureChanged(label, scale, skip, width)
	}
	return label.skip != skip || label.width != width || renderer.pictureChanged(label, scale, skip, width)
}

// allowClearType reports whether label textures may hold ClearType coverage.
// ClearType blends per channel with what is under the text, so it needs an
// opaque target: an ordinary window is opaque, and a composed window is opaque
// while its clear color has full alpha (a material or transparent clear is not).
func (renderer *renderer) allowClearType() bool {
	return (renderer.window != 0 && !renderer.usesComposition()) || renderer.color.Alpha >= 1
}

// rasterize draws the label's texture for a target viewport device pixels wide (0 when
// unknown; see window). A label no texture can hold, an image larger than the device
// allows or a line too tall, is left without one and not drawn: one label the device
// cannot hold must not stop the window drawing the others.
func (renderer *renderer) rasterize(label *labelTexture, scale float32, viewport int) error {
	if renderer.reuseLabelPicture(label, scale, viewport) {
		return nil
	}
	skip, width, ok := label.window(scale, viewport)
	rasterScale := platform.LabelRasterScale(&label.label, scale)
	height := int(math.Ceil(float64(label.label.Height * rasterScale)))
	if ok && len(label.label.Bitmap) > 0 {
		width, height = platform.BitmapTextureExtent(label.label, scale)
	}
	if !ok || !platform.LabelTextureFits(width, height) {
		label.dropTexture()
		label.scale = scale
		return nil
	}
	var pixels []byte
	var err error
	label.lcd = false
	label.spans = label.spans[:0]
	if len(label.label.Bitmap) > 0 {
		if pixels, err = bitmapPixels(label.label, width, height); err != nil {
			return err
		}
	} else {
		rasterizer, err := renderer.directRasterizer()
		if err != nil {
			return err
		}
		// ClearType blends per channel with what is under the text: a window's back
		// buffer is opaque unless it is composed over a native material. Warped
		// labels cannot use RGB subpixel layout, so always rasterize grayscale.
		pixels, label.lcd, err = rasterizer.rasterize(label.label, rasterScale, width, height, renderer.allowClearType() && !label.label.HasQuad, skip)
		if err != nil {
			return err
		}
		label.spans = append(label.spans, rasterizer.spans...)
	}
	return renderer.uploadLabel(label, pixels, scale, skip, width, height)
}

// uploadLabel gives a label the pixels just rasterized for it: it rewrites the
// texture when its size did not change, and makes one otherwise. The label's
// lcd and spans are already set by the caller that made the pixels.
func (renderer *renderer) uploadLabel(label *labelTexture, pixels []byte, scale float32, skip, width, height int) error {
	if key, eligible := renderer.pictureKey(label, scale, skip, width, height); eligible {
		return renderer.uploadLabelPicture(label, key, pixels, width, height)
	}
	if label.picture != nil {
		label.dropTexture()
	}
	if label.texture != 0 && label.view != 0 && label.width == width && label.height == height {
		// The same size as the texture it replaces: write the new pixels into it.
		if err := renderer.writeLabel(label.texture, pixels, width, height); err != nil {
			return err
		}
		label.scale, label.skip, label.stale = scale, skip, false
		renderer.labelRebuilds++
		return nil
	}
	description := textureDesc{Width: uint32(width), Height: uint32(height), Mips: 1, Array: 1, Format: 87, Samples: 1, Bind: 8}
	description.Usage, description.CPU = renderer.mutableResourceUsage()
	data := resourceData{Data: unsafe.Pointer(&pixels[0]), Pitch: uint32(width * 4)}
	release(&label.view)
	release(&label.texture)
	if err := hresult(comCall3(renderer.device, 5, uintptr(unsafe.Pointer(&description)), uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&label.texture)))); err != nil {
		err = fmt.Errorf("create mutable label texture: %w", err)
		if renderer.lowMemoryUploads {
			return lowMemoryUploadError(err)
		}
		return err
	}
	if err := hresult(comCall3(renderer.device, 7, label.texture, 0, uintptr(unsafe.Pointer(&label.view)))); err != nil {
		release(&label.texture)
		err = fmt.Errorf("create mutable label texture view: %w", err)
		if renderer.lowMemoryUploads {
			return lowMemoryUploadError(err)
		}
		return err
	}
	label.scale = scale
	label.width, label.height = width, height
	label.skip = skip
	label.stale = false
	renderer.labelRebuilds++
	return nil
}

// bitmapPixels is the pixels of an image label at width by height: a tight copy of the
// bitmap, or the bitmap averaged down to that size when it is smaller than the bitmap.
func bitmapPixels(label platform.TextLabel, width, height int) ([]byte, error) {
	if width <= 0 || height <= 0 || label.BitmapStride < label.BitmapWidth*4 {
		return nil, fmt.Errorf("windows: invalid bitmap dimensions")
	}
	required := (label.BitmapHeight-1)*label.BitmapStride + label.BitmapWidth*4
	if required < 0 || len(label.Bitmap) < required {
		return nil, fmt.Errorf("windows: short bitmap payload")
	}
	if width != label.BitmapWidth || height != label.BitmapHeight {
		pixels := platform.ResampleBGRA(label.Bitmap, label.BitmapStride, label.BitmapWidth, label.BitmapHeight, width, height)
		if pixels == nil {
			return nil, fmt.Errorf("windows: cannot resample bitmap to %dx%d", width, height)
		}
		return pixels, nil
	}
	pixels := make([]byte, width*height*4)
	for row := 0; row < height; row++ {
		copy(pixels[row*width*4:(row+1)*width*4], label.Bitmap[row*label.BitmapStride:row*label.BitmapStride+width*4])
	}
	return pixels, nil
}

func printableASCII(value string) bool {
	for index := range len(value) {
		if value[index] < 0x20 || value[index] >= 0x7f {
			return false
		}
	}
	return value != ""
}

// isSingleCharacter reports whether text is one rune, possibly followed by
// combining marks.
func isSingleCharacter(text string) bool {
	count := 0
	for _, r := range text {
		if count > 0 && unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
			continue
		}
		count++
	}
	return count == 1
}

// MeasureMono reports the fixed-pitch font's character cell at a size: the
// advance of one character and the height of one line.
func MeasureMono(size float32, face gfx.MonoFace) (width, height float32, err error) {
	engine, err := theTextEngine()
	if err != nil {
		return 0, 0, err
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	metrics, err := engine.services.measureMonoIn(monoFamily(face), "M", size, 0)
	if err != nil {
		return 0, 0, err
	}
	return metrics.Width, metrics.Height, nil
}

// MeasureText is the width and the vertical metrics of one line of the system UI font,
// shaped as the text engine shapes it.
func MeasureText(value string, size, weight float32) (text.Metrics, error) {
	engine, err := theTextEngine()
	if err != nil {
		return text.Metrics{}, err
	}
	return engine.metrics(value, size, weight)
}

// NewTextMeasurer is MeasureText as a text.MeasureFunc. There is nothing to close: the
// measure shares the process's text engine.
func NewTextMeasurer() (text.MeasureFunc, func(), error) {
	engine, err := theTextEngine()
	if err != nil {
		return nil, nil, err
	}
	return engine.metrics, func() {}, nil
}

func (services *textServices) measure(value string, size, weight float32) (text.Metrics, error) {
	return services.measureIn("Segoe UI", value, size, weight)
}

func (services *textServices) measureIn(typeface, value string, size, weight float32) (text.Metrics, error) {
	return services.measureWeightIn(typeface, value, size, nativeFontWeight(weight))
}

// measureMonoIn is measureIn at the weight the application named for fixed-pitch
// text: the cell a terminal is laid out on and the box drawing strokes that come
// with it follow the face the terminal actually draws.
func (services *textServices) measureMonoIn(typeface, value string, size, weight float32) (text.Metrics, error) {
	return services.measureWeightIn(typeface, value, size, services.monoWeight(weight))
}

// CreateTextLayout takes a count, so embedded NULs are part of the text.
// Each UTF-8 byte needs at most one UTF-16 unit. Keep a non-nil pointer for
// an empty layout too, without adding a terminator to the count.
func layoutUnits(value string) []uint16 {
	units := make([]uint16, 0, max(1, len(value)))
	for _, r := range value {
		units = utf16.AppendRune(units, r)
	}
	return units
}

// measureWeightIn lays value out in typeface at a DirectWrite weight and reports its
// metrics.
func (services *textServices) measureWeightIn(typeface, value string, size float32, weight uint32) (text.Metrics, error) {
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return text.Metrics{}, fmt.Errorf("windows: invalid font size")
	}
	format, err := services.formatWeight(typeface, size, weight, false)
	if err != nil {
		return text.Metrics{}, err
	}
	defer release(&format)
	units := layoutUnits(value)
	var layout uintptr
	status := services.createLayout(services.write, unsafe.SliceData(units), uint32(len(units)), format, 1000000, 1000000, &layout)
	if err := hresult(status); err != nil {
		return text.Metrics{}, err
	}
	defer release(&layout)
	var metrics textMetrics
	if err := hresult(comCall1(layout, 60, uintptr(unsafe.Pointer(&metrics)))); err != nil {
		return text.Metrics{}, err
	}
	if metrics.Lines > 1024 {
		return text.Metrics{}, fmt.Errorf("windows: text measurement exceeds line limit")
	}
	lines := make([]lineMetrics, max(1, int(metrics.Lines)))
	var count uint32
	if err := hresult(comCall3(layout, 59, uintptr(unsafe.Pointer(&lines[0])), uintptr(len(lines)), uintptr(unsafe.Pointer(&count)))); err != nil {
		return text.Metrics{}, err
	}
	line := lines[0]
	return text.Metrics{Width: metrics.WidthTrailing, Height: metrics.Height, Ascent: line.Baseline, Descent: line.Height - line.Baseline}, nil
}

// Method slots of IDWriteFactory, IDWriteFontCollection, IDWriteFontFamily, IDWriteFont
// and IDWriteFontFace (checked against dwrite.h).
const (
	writeFactoryGetSystemFontCollection = 3
	writeCollectionGetFontFamily        = 4
	writeCollectionFindFamilyName       = 5
	writeFontFamilyGetFirstMatchingFont = 7
	writeFontGetMetrics                 = 11
	writeFontCreateFontFace             = 13
	writeFontFaceGetDesignGlyphMetrics  = 10
	writeFontFaceGetGlyphIndices        = 11
)

// writeFontMetrics is DWRITE_FONT_METRICS: the face's design units per em and the
// thicknesses and positions the font draws its rules with.
type writeFontMetrics struct {
	DesignUnitsPerEm, Ascent, Descent uint16
	LineGap                           int16
	CapHeight, XHeight                uint16
	UnderlinePosition                 int16
	UnderlineThickness                uint16
	StrikethroughPosition             int16
	StrikethroughThickness            uint16
}

// writeGlyphMetrics is DWRITE_GLYPH_METRICS: a glyph's advance and the bearings around
// its ink, in design units.
type writeGlyphMetrics struct {
	LeftSideBearing   int32
	AdvanceWidth      uint32
	RightSideBearing  int32
	TopSideBearing    int32
	AdvanceHeight     uint32
	BottomSideBearing int32
	VerticalOriginY   int32
}

// boxStrokes reports the thicknesses, in logical pixels, of the strokes typeface's face at
// weight draws a light (U+2502) and a heavy (U+2503) box drawing line with: the ink width of
// each glyph, or 0 when DirectWrite cannot report it or the face lacks the glyph.
func (services *textServices) boxStrokes(typeface string, size, weight float32) (light, heavy float32) {
	if size <= 0 || typeface == "" {
		return 0, 0
	}
	familyName, err := syscall.UTF16PtrFromString(typeface)
	if err != nil {
		return 0, 0
	}
	// The collection every text format is made from: the application's fonts and the
	// system's, or the system's alone. A registered collection is held by the process
	// and must outlive the use; its read lock keeps it from being released meanwhile.
	customFonts.RLock()
	collection, owned := customFonts.collection, false
	if collection == 0 {
		customFonts.RUnlock()
		status := comCall2(services.write, writeFactoryGetSystemFontCollection, uintptr(unsafe.Pointer(&collection)), 0)
		if err = hresult(status); err != nil || collection == 0 {
			return 0, 0
		}
		owned = true
	} else {
		defer customFonts.RUnlock()
	}
	if owned {
		defer release(&collection)
	}
	var index, exists uint32
	if err := hresult(comCall3(collection, writeCollectionFindFamilyName, uintptr(unsafe.Pointer(familyName)), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))); err != nil || exists == 0 {
		return 0, 0
	}
	var family, font uintptr
	if err := hresult(comCall2(collection, writeCollectionGetFontFamily, uintptr(index), uintptr(unsafe.Pointer(&family)))); err != nil {
		return 0, 0
	}
	defer release(&family)
	const (
		stretchNormal = 5
		styleNormal   = 0
	)
	if err := hresult(comCall4(family, writeFontFamilyGetFirstMatchingFont, uintptr(services.monoWeight(weight)), stretchNormal, styleNormal, uintptr(unsafe.Pointer(&font)))); err != nil {
		return 0, 0
	}
	defer release(&font)
	var fontMetrics writeFontMetrics
	if err := hresult(comCall1(font, writeFontGetMetrics, uintptr(unsafe.Pointer(&fontMetrics)))); err != nil || fontMetrics.DesignUnitsPerEm == 0 {
		return 0, 0
	}
	var face uintptr
	if err := hresult(comCall1(font, writeFontCreateFontFace, uintptr(unsafe.Pointer(&face)))); err != nil || face == 0 {
		return 0, 0
	}
	defer release(&face)
	codepoints := [2]uint32{0x2502, 0x2503} // │ ┃
	var glyphs [2]uint16
	if err := hresult(comCall3(face, writeFontFaceGetGlyphIndices, uintptr(unsafe.Pointer(&codepoints[0])), uintptr(len(codepoints)), uintptr(unsafe.Pointer(&glyphs[0])))); err != nil {
		return 0, 0
	}
	var glyphMetrics [2]writeGlyphMetrics
	if err := hresult(comCall4(face, writeFontFaceGetDesignGlyphMetrics, uintptr(unsafe.Pointer(&glyphs[0])), uintptr(len(glyphs)), uintptr(unsafe.Pointer(&glyphMetrics[0])), 0)); err != nil {
		return 0, 0
	}
	em := float32(fontMetrics.DesignUnitsPerEm)
	stroke := func(glyph uint16, metrics writeGlyphMetrics) float32 {
		if glyph == 0 {
			return 0
		}
		ink := int32(metrics.AdvanceWidth) - metrics.LeftSideBearing - metrics.RightSideBearing
		if ink <= 0 {
			return 0
		}
		return float32(ink) / em * size
	}
	return stroke(glyphs[0], glyphMetrics[0]), stroke(glyphs[1], glyphMetrics[1])
}
