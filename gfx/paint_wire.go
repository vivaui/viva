package gfx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// A canvas can be painted in one process and shown in another. PaintEncoder writes
// what a canvas painted as bytes; PaintDecoder rebuilds the same primitives on a
// canvas of the receiving process, which embeds it (Canvas.Embed) and draws it with
// its own renderer, fonts and glyph caches. Hit regions, focus and transitions stay
// with the process that paints: only what is drawn travels.
//
// Pictures travel apart from the frames that show them. An asset message carries the
// pixels of each picture once and must be applied in order; a frame names pictures by
// number, so a receiver that fell behind may skip frames, never asset messages.

const (
	paintWireVersion = 1

	// The limits a received frame must keep. They are far above what a window
	// paints; a frame past one of them is refused as a whole.
	maxWirePrimitives = 1 << 18
	maxWireTextBytes  = 1 << 20
	maxWireTextSize   = 1 << 12
	maxWireFaces      = 256
	maxWirePictures   = 4096
	maxWirePixels     = 64 << 20
	// maxWireLayer keeps a layer far from wrapping around when the receiver adds its own.
	maxWireLayer = 1 << 12

	// pictureIdleFrames is how many frames a picture may go unused before the
	// receiver is told to drop it.
	pictureIdleFrames = 240
)

// ErrPaintWire reports a frame or an asset message that cannot be decoded.
var ErrPaintWire = errors.New("gfx: malformed paint data")

const (
	wireHasClip = 1 << iota
	wireShaded
	wireCoverage
	wireHasQuad
	wireMono
	wireItalic
	wireBackdrop
	wireDevicePixels
)

const (
	assetPicture = 1
	assetDrop    = 2
)

type pictureKey struct {
	id            uint64
	width, height int
}

type sentPicture struct {
	number  uint32
	version uint32
	used    uint64
}

// PaintEncoder writes the paint of one canvas after another for one receiver. It
// remembers which pictures the receiver has. The zero value is ready.
type PaintEncoder struct {
	pictures map[pictureKey]*sentPicture
	next     uint32
	frame    uint64
	faces    []MonoFace
}

// Encode appends the pictures canvas shows and the receiver does not have to assets,
// and the paint itself to frame, and returns both. An empty assets needs no message.
func (encoder *PaintEncoder) Encode(canvas *Canvas, assets, frame []byte) (newAssets, newFrame []byte) {
	encoder.frame++
	if encoder.pictures == nil {
		encoder.pictures = make(map[pictureKey]*sentPicture)
	}
	encoder.faces = encoder.faces[:0]
	for index := range canvas.texts {
		encoder.noteFace(canvas.texts[index].Style.MonoFace)
		encoder.noteFace(MonoFace(canvas.texts[index].Style.Face))
	}

	frame = append(frame, paintWireVersion)
	frame = append32(frame, uint32(len(encoder.faces)))
	for _, face := range encoder.faces {
		frame = append32(frame, uint32(face))
		frame = appendText(frame, MonoFamilyName(face))
		classic := byte(0)
		if MonoIsClassic(face) {
			classic = 1
		}
		frame = append(frame, classic)
		fallbacks := MonoFallbacks(face)
		frame = append(frame, byte(len(fallbacks)))
		for _, name := range fallbacks {
			frame = appendText(frame, name)
		}
	}
	frame = append32(frame, canvas.order)

	frame = append32(frame, uint32(len(canvas.rectangles)))
	for index := range canvas.rectangles {
		rectangle := &canvas.rectangles[index]
		frame = appendHead(frame, rectangle.Layer, rectangle.Order, 0, rectangle.ClipOf, rectangle.HasClip)
		frame = appendRect(frame, rectangle.Bounds)
		frame = appendColor(frame, rectangle.Color)
		frame = appendFloat(frame, rectangle.Radius)
	}
	frame = append32(frame, uint32(len(canvas.triangles)))
	for index := range canvas.triangles {
		triangle := &canvas.triangles[index]
		flags := uint16(0)
		if triangle.Shaded {
			flags |= wireShaded
		}
		if triangle.Coverage != nil {
			flags |= wireCoverage
		}
		frame = appendHead(frame, triangle.Layer, triangle.Order, flags, triangle.ClipOf, triangle.HasClip)
		for _, point := range triangle.Points {
			frame = appendPoint(frame, point)
		}
		frame = appendColor(frame, triangle.Color)
		frame = append(frame, triangle.EdgeMask)
		if triangle.Shaded {
			frame = appendColor(appendColor(frame, triangle.Shade[0]), triangle.Shade[1])
		}
		if coverage := triangle.Coverage; coverage != nil {
			for _, point := range coverage.Points {
				frame = appendPoint(frame, point)
			}
			frame = append(frame, coverage.EdgeMask)
		}
	}
	frame = append32(frame, uint32(len(canvas.shadows)))
	for index := range canvas.shadows {
		shadow := &canvas.shadows[index]
		frame = appendHead(frame, shadow.Layer, shadow.Order, 0, shadow.ClipOf, shadow.HasClip)
		frame = appendRect(frame, shadow.Bounds)
		frame = appendFloat(frame, shadow.Radius)
		frame = appendColor(frame, shadow.Color)
		frame = appendFloat(appendFloat(appendFloat(appendFloat(frame, shadow.Style.OffsetX), shadow.Style.OffsetY), shadow.Style.Blur), shadow.Style.Spread)
	}

	countAt := len(frame)
	frame = append32(frame, 0)
	images := uint32(0)
	for index := range canvas.images {
		image := &canvas.images[index]
		if image.Texture != nil {
			continue // a texture handle means nothing in another process
		}
		var number uint32
		number, assets = encoder.picture(image.Bitmap, assets)
		flags := uint16(0)
		if image.Backdrop {
			flags |= wireBackdrop
		}
		if image.DevicePixels {
			flags |= wireDevicePixels
		}
		frame = appendHead(frame, image.Layer, image.Order, flags, image.ClipOf, image.HasClip)
		frame = append32(frame, number)
		frame = appendRect(appendRect(frame, image.Source), image.Bounds)
		frame = appendFloat(appendFloat(frame, image.Radius), image.Fade)
		images++
	}
	binary.LittleEndian.PutUint32(frame[countAt:], images)

	frame = append32(frame, uint32(len(canvas.runs)))
	for index := range canvas.runs {
		run := &canvas.runs[index]
		frame = append32(append32(append32(frame, uint32(run.Column)), uint32(run.Bytes)), uint32(run.Cells))
		frame = appendFloat(appendColor(frame, run.Color), run.Weight)
		frame = append(frame, boolBit(run.Italic, 0)|boolBit(run.Underline, 1)|boolBit(run.Strike, 2)|boolBit(run.Ligatures, 3))
	}
	frame = append32(frame, uint32(len(canvas.texts)))
	for index := range canvas.texts {
		text := &canvas.texts[index]
		flags := uint16(0)
		if text.HasQuad {
			flags |= wireHasQuad
		}
		if text.Style.Mono {
			flags |= wireMono
		}
		if text.Style.Italic {
			flags |= wireItalic
		}
		frame = appendHead(frame, text.Layer, text.Order, flags, text.ClipOf, text.HasClip)
		frame = appendText(frame, text.Value)
		frame = appendRect(frame, text.Bounds)
		frame = appendFloat(appendFloat(frame, text.Style.Size), text.Style.Weight)
		frame = appendColor(frame, text.Style.Color)
		frame = append32(append32(frame, uint32(text.Style.Face)), uint32(text.Style.MonoFace))
		frame = append(frame, byte(text.Style.Direction))
		frame = appendFloat(appendFloat(frame, text.CellWidth), text.Baseline)
		frame = append32(append32(frame, uint32(text.RunFirst)), uint32(text.RunCount))
		frame = append32(frame, text.Identity.Owner)
		frame = binary.LittleEndian.AppendUint64(frame, text.Identity.Item)
		if text.HasQuad {
			for corner := range text.Quad {
				frame = appendColor(appendPoint(frame, text.Quad[corner]), text.Tint[corner])
			}
		}
	}
	return encoder.dropIdle(assets), frame
}

func (encoder *PaintEncoder) noteFace(face MonoFace) {
	if face <= MonoClassic || len(encoder.faces) == maxWireFaces {
		return
	}
	for _, known := range encoder.faces {
		if known == face {
			return
		}
	}
	encoder.faces = append(encoder.faces, face)
}

// picture returns the number the receiver knows bitmap by, sending its pixels when
// they are new or changed.
func (encoder *PaintEncoder) picture(bitmap Bitmap, assets []byte) (uint32, []byte) {
	key := pictureKey{id: bitmap.ID, width: bitmap.Width, height: bitmap.Height}
	sent := encoder.pictures[key]
	if sent != nil {
		sent.used = encoder.frame
		if sent.version == bitmap.Version {
			return sent.number, assets
		}
		sent.version = bitmap.Version
	} else {
		encoder.next++
		sent = &sentPicture{number: encoder.next, version: bitmap.Version, used: encoder.frame}
		encoder.pictures[key] = sent
	}
	assets = append(assets, assetPicture)
	assets = append32(append32(append32(append32(assets, sent.number), bitmap.Version), uint32(bitmap.Width)), uint32(bitmap.Height))
	for row := 0; row < bitmap.Height; row++ {
		start := row * bitmap.Stride
		assets = append(assets, bitmap.Pix[start:start+bitmap.Width*4]...)
	}
	return sent.number, assets
}

func (encoder *PaintEncoder) dropIdle(assets []byte) []byte {
	if encoder.frame%pictureIdleFrames != 0 {
		return assets
	}
	for key, sent := range encoder.pictures {
		if encoder.frame-sent.used >= pictureIdleFrames {
			assets = append32(append(assets, assetDrop), sent.number)
			delete(encoder.pictures, key)
		}
	}
	return assets
}

// PaintDecoder rebuilds the frames of one PaintEncoder. Namespace keeps the pictures
// of one sender apart from every other picture of the receiving process; give each
// sender a number of its own below 1<<22. It is not safe for concurrent use.
type PaintDecoder struct {
	Namespace uint32

	pictures map[uint32]Bitmap
	pixels   int
	faces    map[uint32]MonoFace
	// words are the texts of the last frames, so a label that did not change is
	// not allocated again.
	words, lastWords map[string]string
}

// Assets applies one asset message.
func (decoder *PaintDecoder) Assets(data []byte) error {
	reader := wireReader{data: data}
	if decoder.pictures == nil {
		decoder.pictures = make(map[uint32]Bitmap)
	}
	for len(reader.data) > 0 && reader.err == nil {
		switch kind := reader.byte(); kind {
		case assetPicture:
			number, version := reader.uint32(), reader.uint32()
			width, height := int(reader.uint32()), int(reader.uint32())
			if width <= 0 || height <= 0 || width > 1<<15 || height > 1<<15 {
				return fmt.Errorf("%w: picture of %dx%d", ErrPaintWire, width, height)
			}
			pixels := reader.bytes(width * height * 4)
			if reader.err != nil {
				return reader.err
			}
			old, known := decoder.pictures[number]
			if !known && len(decoder.pictures) >= maxWirePictures || decoder.pixels-len(old.Pix)+len(pixels) > maxWirePixels {
				return fmt.Errorf("%w: too many pictures", ErrPaintWire)
			}
			decoder.pixels += len(pixels) - len(old.Pix)
			decoder.pictures[number] = Bitmap{
				Pix: append([]byte(nil), pixels...), Width: width, Height: height, Stride: width * 4,
				ID: 1<<63 | uint64(decoder.Namespace&(1<<22-1))<<32 | uint64(number), Version: version,
			}
		case assetDrop:
			number := reader.uint32()
			decoder.pixels -= len(decoder.pictures[number].Pix)
			delete(decoder.pictures, number)
		default:
			return fmt.Errorf("%w: asset kind %d", ErrPaintWire, kind)
		}
	}
	return reader.err
}

// Decode replaces what base and over painted with the frame: base gets the content
// of layer zero and over everything floating above it, which a receiver may show
// outside the region base is clipped to. On an error both are left empty.
func (decoder *PaintDecoder) Decode(frame []byte, base, over *Canvas) error {
	base.clearPaint()
	over.clearPaint()
	if err := decoder.decode(frame, base, over); err != nil {
		base.clearPaint()
		over.clearPaint()
		return err
	}
	return nil
}

func (decoder *PaintDecoder) decode(frame []byte, base, over *Canvas) error {
	reader := wireReader{data: frame}
	if version := reader.byte(); reader.err == nil && version != paintWireVersion {
		return fmt.Errorf("%w: version %d", ErrPaintWire, version)
	}
	if decoder.faces == nil {
		decoder.faces = make(map[uint32]MonoFace)
	}
	clear(decoder.faces)
	for range reader.count(maxWireFaces) {
		number, family, classic := reader.uint32(), reader.text(maxMonoFamilyName), reader.byte() != 0
		var fallbacks [MaxMonoFallbacks]string
		names := int(reader.byte())
		if names > len(fallbacks) {
			return fmt.Errorf("%w: %d fallback fonts", ErrPaintWire, names)
		}
		for index := range names {
			fallbacks[index] = reader.text(maxMonoFamilyName)
		}
		if reader.err != nil {
			return reader.err
		}
		face := MonoSystem
		if classic {
			face = MonoClassic
		} else if family != "" {
			face = MonoFamily(family)
		}
		decoder.faces[number] = MonoStack(face, fallbacks[:names]...)
	}
	order := reader.uint32()
	base.order, over.order = order, order
	target := func(layer uint16) *Canvas {
		if layer == 0 {
			return base
		}
		return over
	}

	for range reader.count(maxWirePrimitives) {
		var item Rectangle
		item.Layer, item.Order, _, item.ClipOf, item.HasClip = reader.head()
		item.Bounds, item.Color, item.Radius = reader.rect(), reader.color(), reader.float()
		canvas := target(item.Layer)
		canvas.rectangles = append(canvas.rectangles, item)
	}
	for range reader.count(maxWirePrimitives) {
		var item Triangle
		var flags uint16
		item.Layer, item.Order, flags, item.ClipOf, item.HasClip = reader.head()
		for index := range item.Points {
			item.Points[index] = reader.point()
		}
		item.Color, item.EdgeMask = reader.color(), reader.byte()
		if flags&wireShaded != 0 {
			item.Shaded, item.Shade = true, [2]Color{reader.color(), reader.color()}
		}
		if flags&wireCoverage != 0 {
			coverage := &StrokeCoverage{}
			for index := range coverage.Points {
				coverage.Points[index] = reader.point()
			}
			coverage.EdgeMask = reader.byte()
			item.Coverage = coverage
		}
		canvas := target(item.Layer)
		canvas.triangles = append(canvas.triangles, item)
	}
	for range reader.count(maxWirePrimitives) {
		var item Shadow
		item.Layer, item.Order, _, item.ClipOf, item.HasClip = reader.head()
		item.Bounds, item.Radius, item.Color = reader.rect(), reader.float(), reader.color()
		item.Style = ShadowStyle{OffsetX: reader.float(), OffsetY: reader.float(), Blur: reader.float(), Spread: reader.float()}
		canvas := target(item.Layer)
		canvas.shadows = append(canvas.shadows, item)
	}
	for range reader.count(maxWirePrimitives) {
		var item Image
		var flags uint16
		item.Layer, item.Order, flags, item.ClipOf, item.HasClip = reader.head()
		number := reader.uint32()
		item.Source, item.Bounds = reader.rect(), reader.rect()
		item.Radius, item.Fade = reader.float(), reader.float()
		item.Backdrop, item.DevicePixels = flags&wireBackdrop != 0, flags&wireDevicePixels != 0
		if reader.err != nil {
			return reader.err
		}
		bitmap, known := decoder.pictures[number]
		if !known {
			return fmt.Errorf("%w: picture %d was not sent", ErrPaintWire, number)
		}
		item.Bitmap = bitmap
		canvas := target(item.Layer)
		canvas.images = append(canvas.images, item)
	}
	// The runs are shared by the texts of both canvases, so each gets all of them.
	for range reader.count(maxWirePrimitives) {
		run := TextRun{Column: int32(reader.uint32()), Bytes: int32(reader.uint32()), Cells: int32(reader.uint32()), Color: reader.color(), Weight: reader.float()}
		bits := reader.byte()
		run.Italic, run.Underline, run.Strike, run.Ligatures = bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0
		base.runs = append(base.runs, run)
	}
	over.runs = append(over.runs, base.runs...)
	if decoder.words == nil {
		decoder.words, decoder.lastWords = make(map[string]string), make(map[string]string)
	}
	decoder.words, decoder.lastWords = decoder.lastWords, decoder.words
	clear(decoder.words)
	for range reader.count(maxWirePrimitives) {
		var item Text
		var flags uint16
		item.Layer, item.Order, flags, item.ClipOf, item.HasClip = reader.head()
		item.Value = decoder.word(reader.raw(maxWireTextBytes))
		item.Bounds = reader.rect()
		item.Style.Size, item.Style.Weight, item.Style.Color = reader.float(), reader.float(), reader.color()
		face, mono := reader.uint32(), reader.uint32()
		item.Style.Face, item.Style.MonoFace = FontFace(decoder.face(face)), decoder.face(mono)
		item.Style.Direction = TextDirection(reader.byte())
		item.Style.Mono, item.Style.Italic = flags&wireMono != 0, flags&wireItalic != 0
		item.CellWidth, item.Baseline = reader.float(), reader.float()
		item.RunFirst, item.RunCount = int32(reader.uint32()), int32(reader.uint32())
		item.Identity.Owner, item.Identity.Item = reader.uint32(), reader.uint64()
		if flags&wireHasQuad != 0 {
			item.HasQuad = true
			for corner := range item.Quad {
				item.Quad[corner], item.Tint[corner] = reader.point(), reader.color()
			}
		}
		if reader.err != nil {
			return reader.err
		}
		if item.RunCount < 0 || item.RunFirst < 0 || int64(item.RunFirst)+int64(item.RunCount) > int64(len(base.runs)) {
			return fmt.Errorf("%w: text runs out of range", ErrPaintWire)
		}
		if item.Style.Direction > DirectionRTL || item.Style.Size < 0 || item.Style.Size > maxWireTextSize {
			return fmt.Errorf("%w: text style", ErrPaintWire)
		}
		covered := int64(0)
		for _, run := range base.runs[item.RunFirst : item.RunFirst+item.RunCount] {
			if run.Bytes < 0 || run.Cells < 0 {
				return fmt.Errorf("%w: text run", ErrPaintWire)
			}
			covered += int64(run.Bytes)
		}
		if covered > int64(len(item.Value)) {
			return fmt.Errorf("%w: runs longer than their text", ErrPaintWire)
		}
		// The sender's identities mean nothing beside the receiver's own labels.
		item.Identity = TextIdentity{}
		canvas := target(item.Layer)
		canvas.texts = append(canvas.texts, item)
	}
	if reader.err != nil {
		return reader.err
	}
	if len(reader.data) != 0 {
		return fmt.Errorf("%w: %d bytes left over", ErrPaintWire, len(reader.data))
	}
	return nil
}

func (decoder *PaintDecoder) face(number uint32) MonoFace {
	if number <= uint32(MonoClassic) {
		return MonoFace(number)
	}
	return decoder.faces[number]
}

func (decoder *PaintDecoder) word(raw []byte) string {
	if word, ok := decoder.words[string(raw)]; ok {
		return word
	}
	word, ok := decoder.lastWords[string(raw)]
	if !ok {
		word = string(raw)
	}
	decoder.words[word] = word
	return word
}

// Painted reports whether the canvas holds anything to draw.
func (canvas *Canvas) Painted() bool {
	return len(canvas.rectangles)+len(canvas.triangles)+len(canvas.shadows)+len(canvas.images)+len(canvas.texts) > 0
}

func (canvas *Canvas) clearPaint() {
	canvas.rectangles = canvas.rectangles[:0]
	clear(canvas.triangles)
	canvas.triangles = canvas.triangles[:0]
	canvas.shadows = canvas.shadows[:0]
	clear(canvas.images)
	canvas.images = canvas.images[:0]
	clear(canvas.texts)
	canvas.texts = canvas.texts[:0]
	canvas.runs = canvas.runs[:0]
	canvas.order = 0
}

func append32(dst []byte, value uint32) []byte { return binary.LittleEndian.AppendUint32(dst, value) }
func appendFloat(dst []byte, value float32) []byte {
	return binary.LittleEndian.AppendUint32(dst, math.Float32bits(value))
}
func appendPoint(dst []byte, value Point) []byte {
	return appendFloat(appendFloat(dst, value.X), value.Y)
}
func appendRect(dst []byte, value Rect) []byte {
	return appendFloat(appendFloat(appendFloat(appendFloat(dst, value.X), value.Y), value.Width), value.Height)
}
func appendColor(dst []byte, value Color) []byte {
	return appendFloat(appendFloat(appendFloat(appendFloat(dst, value.Red), value.Green), value.Blue), value.Alpha)
}
func appendText(dst []byte, value string) []byte {
	return append(append32(dst, uint32(len(value))), value...)
}
func appendHead(dst []byte, layer uint16, order uint32, flags uint16, clip Rect, clipped bool) []byte {
	if clipped {
		flags |= wireHasClip
	}
	dst = binary.LittleEndian.AppendUint16(dst, layer)
	dst = append32(dst, order)
	dst = binary.LittleEndian.AppendUint16(dst, flags)
	if clipped {
		dst = appendRect(dst, clip)
	}
	return dst
}
func boolBit(value bool, bit uint) byte {
	if value {
		return 1 << bit
	}
	return 0
}

// wireReader reads the wire's fields; after the first failure every read is zero.
type wireReader struct {
	data []byte
	err  error
}

func (reader *wireReader) bytes(size int) []byte {
	if reader.err != nil || size < 0 || size > len(reader.data) {
		if reader.err == nil {
			reader.err = fmt.Errorf("%w: truncated", ErrPaintWire)
		}
		return nil
	}
	taken := reader.data[:size]
	reader.data = reader.data[size:]
	return taken
}

func (reader *wireReader) byte() byte {
	if data := reader.bytes(1); data != nil {
		return data[0]
	}
	return 0
}

func (reader *wireReader) uint16() uint16 {
	if data := reader.bytes(2); data != nil {
		return binary.LittleEndian.Uint16(data)
	}
	return 0
}

func (reader *wireReader) uint32() uint32 {
	if data := reader.bytes(4); data != nil {
		return binary.LittleEndian.Uint32(data)
	}
	return 0
}

func (reader *wireReader) uint64() uint64 {
	if data := reader.bytes(8); data != nil {
		return binary.LittleEndian.Uint64(data)
	}
	return 0
}

// float reads a number a renderer can use: a value that is not finite fails the frame.
func (reader *wireReader) float() float32 {
	value := math.Float32frombits(reader.uint32())
	if value != value || value > math.MaxFloat32 || value < -math.MaxFloat32 {
		if reader.err == nil {
			reader.err = fmt.Errorf("%w: number is not finite", ErrPaintWire)
		}
		return 0
	}
	return value
}

func (reader *wireReader) layer() uint16 {
	value := reader.uint16()
	if value > maxWireLayer {
		if reader.err == nil {
			reader.err = fmt.Errorf("%w: layer %d", ErrPaintWire, value)
		}
		return 0
	}
	return value
}

func (reader *wireReader) point() Point { return Point{X: reader.float(), Y: reader.float()} }
func (reader *wireReader) rect() Rect {
	return Rect{X: reader.float(), Y: reader.float(), Width: reader.float(), Height: reader.float()}
}
func (reader *wireReader) color() Color {
	return Color{Red: reader.float(), Green: reader.float(), Blue: reader.float(), Alpha: reader.float()}
}

func (reader *wireReader) raw(limit int) []byte {
	size := reader.uint32()
	if reader.err == nil && size > uint32(limit) {
		reader.err = fmt.Errorf("%w: text of %d bytes", ErrPaintWire, size)
	}
	return reader.bytes(int(size))
}

func (reader *wireReader) text(limit int) string { return string(reader.raw(limit)) }

// count reads how many items follow, refusing more than limit or than the bytes left
// could hold.
func (reader *wireReader) count(limit int) int {
	size := reader.uint32()
	if reader.err == nil && (size > uint32(limit) || int(size) > len(reader.data)) {
		reader.err = fmt.Errorf("%w: %d items", ErrPaintWire, size)
	}
	if reader.err != nil {
		return 0
	}
	return int(size)
}

func (reader *wireReader) head() (layer uint16, order uint32, flags uint16, clip Rect, clipped bool) {
	layer, order, flags = reader.layer(), reader.uint32(), reader.uint16()
	if flags&wireHasClip != 0 {
		clip, clipped = reader.rect(), true
	}
	return layer, order, flags, clip, clipped
}

// Region is what a receiver needs of one hit of a painted canvas: where the pointer
// belongs to it, how it looks, and what assistive technology is told.
type Region struct {
	Bounds Rect
	Layer  uint16
	Role   Role
	Cursor PointerCursor
	// Moves is a part of a custom titlebar that drags the window; Semantic is a region
	// without a target, for assistive technology alone.
	Moves, Semantic bool
	// TakesEdge is HitOptions.TakesEdge.
	TakesEdge                            bool
	Disabled, Checked, Selected, Invalid bool
	Expandable, Expanded                 bool
	Label, Value, Hint                   string
	Multiline, Secure                    bool
}

const (
	maxWireRegions = 1 << 14
	// maxWireFieldValue is the longest text of a field without the keyboard that a frame
	// repeats for assistive technology.
	maxWireFieldValue = 1 << 10
)

// AppendRegions writes the hits canvas declared, back to front.
func AppendRegions(dst []byte, canvas *Canvas) []byte {
	dst = append32(dst, uint32(min(len(canvas.hits), maxWireRegions)))
	for index := range canvas.hits[:min(len(canvas.hits), maxWireRegions)] {
		hit := &canvas.hits[index]
		flags := uint16(boolBit(hit.MovesWindow, 0)) | uint16(boolBit(hit.Container, 1)) | uint16(boolBit(hit.TakesEdge, 2)) |
			uint16(boolBit(hit.Disabled, 3)) | uint16(boolBit(hit.Checked, 4)) | uint16(boolBit(hit.Selected, 5)) |
			uint16(boolBit(hit.Invalid, 6)) | uint16(boolBit(hit.Expandable, 7)) | uint16(boolBit(hit.Expanded, 0)|boolBit(hit.Multiline, 1)|boolBit(hit.Secure, 2))<<8
		dst = appendRect(dst, hit.Bounds)
		dst = binary.LittleEndian.AppendUint16(dst, hit.Layer)
		dst = append(dst, byte(hit.Role), byte(hit.Cursor))
		dst = binary.LittleEndian.AppendUint16(dst, flags)
		value := hit.Value
		if hit.Secure || hit.Role == RoleTerminal || hit.Role == RoleTextField && len(value) > maxWireFieldValue {
			value = "" // the focused editor's own state carries it
		}
		dst = appendText(appendText(appendText(dst, hit.Label), value), hit.Hint)
	}
	return dst
}

// DecodeRegions reads what AppendRegions wrote into regions, reusing it, and returns
// it with the bytes that follow.
func (decoder *PaintDecoder) DecodeRegions(data []byte, regions []Region) ([]Region, []byte, error) {
	reader := wireReader{data: data}
	regions = regions[:0]
	for range reader.count(maxWireRegions) {
		var region Region
		region.Bounds, region.Layer = reader.rect(), reader.layer()
		region.Role, region.Cursor = Role(reader.byte()), PointerCursor(reader.byte())
		flags := reader.uint16()
		region.Moves, region.Semantic, region.TakesEdge = flags&1 != 0, flags&2 != 0, flags&4 != 0
		region.Disabled, region.Checked, region.Selected, region.Invalid = flags&8 != 0, flags&16 != 0, flags&32 != 0, flags&64 != 0
		region.Expandable, region.Expanded = flags&128 != 0, flags&256 != 0
		region.Multiline, region.Secure = flags&512 != 0, flags&1024 != 0
		region.Label, region.Value, region.Hint = string(reader.raw(maxWireTextBytes)), string(reader.raw(maxWireTextBytes)), string(reader.raw(maxWireTextBytes))
		if reader.err != nil {
			return regions[:0], nil, reader.err
		}
		regions = append(regions, region)
	}
	return regions, reader.data, reader.err
}
