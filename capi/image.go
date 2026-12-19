//go:build darwin || linux || windows

package capi

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxImageBytes        = 16 << 20
	maxImagePixels       = 4096 * 4096
	maxImagePathBytes    = 4096
	maxImagesPerInstance = 256
)

var (
	errImageInvalid  = errors.New("capi: invalid image")
	errImageTooLarge = errors.New("capi: image or file exceeds the size limit")
)

// Image is one decoded image resource of the C ABI: an immutable
// premultiplied BGRA bitmap that ui.Image can paint. VIVA_OP_IMAGE_REGISTER
// returns an opaque handle naming one; VIVA_OP_IMAGE_RELEASE retires it.
type Image struct {
	bitmap gfx.Bitmap
}

// NewImage decodes encoded PNG, JPEG or GIF bytes into a premultiplied BGRA
// bitmap. It rejects empty or undecodable data and pictures larger than the
// host's byte or pixel budget.
func NewImage(data []byte) (*Image, error) {
	if len(data) == 0 {
		return nil, errImageInvalid
	}
	if len(data) > maxImageBytes {
		return nil, errImageTooLarge
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return nil, errImageTooLarge
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxImagePixels {
		return nil, errImageTooLarge
	}
	rgba := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(rgba, rgba.Bounds(), source, bounds.Min, draw.Src)
	pix := make([]byte, width*height*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = rgba.Pix[i+2]
		pix[i+1] = rgba.Pix[i+1]
		pix[i+2] = rgba.Pix[i]
		pix[i+3] = rgba.Pix[i+3]
	}
	return &Image{bitmap: gfx.Bitmap{Pix: pix, Width: width, Height: height, Stride: width * 4}}, nil
}

// LoadImage reads and decodes a PNG, JPEG or GIF file into a premultiplied BGRA
// bitmap, applying the same byte, path and pixel limits as NewImage.
func LoadImage(path string) (*Image, error) {
	if path == "" || len(path) > maxImagePathBytes {
		return nil, errImageInvalid
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errImageInvalid
	}
	if info.Size() > maxImageBytes {
		return nil, errImageTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return NewImage(data)
}

// Bitmap returns the image's immutable premultiplied BGRA pixels, or the zero
// Bitmap after the image was released.
func (img *Image) Bitmap() gfx.Bitmap {
	if img == nil {
		return gfx.Bitmap{}
	}
	return img.bitmap
}

// Release drops the pixels the image holds.
func (img *Image) Release() {
	if img == nil {
		return
	}
	img.bitmap = gfx.Bitmap{}
}

type imageEntry struct {
	img  *Image
	inst *Instance
	gen  uint64
}

var imageRegistry struct {
	mu       sync.Mutex
	byHandle map[uint64]*imageEntry
	next     atomic.Uint64
}

func registerImageResource(s *scope, img *Image) (uint64, int32) {
	handle := imageRegistry.next.Add(1)
	if handle == 0 {
		handle = imageRegistry.next.Add(1)
	}
	bitmap := img.bitmap
	bitmap.ID = handle
	bitmap.Version = 1
	img.bitmap = bitmap
	entry := &imageEntry{img: img, inst: s.inst, gen: s.lifecycle}
	imageRegistry.mu.Lock()
	if imageRegistry.byHandle == nil {
		imageRegistry.byHandle = make(map[uint64]*imageEntry)
	}
	live := 0
	for _, existing := range imageRegistry.byHandle {
		if existing.inst == s.inst {
			live++
		}
	}
	if live >= maxImagesPerInstance {
		imageRegistry.mu.Unlock()
		img.Release()
		return 0, statusLimit
	}
	imageRegistry.byHandle[handle] = entry
	imageRegistry.mu.Unlock()
	return handle, statusOK
}

// lookupImageResource resolves handle for the scope's slot and generation. A
// zero handle is an invalid argument; an unknown, released or other-generation
// handle is stale.
func lookupImageResource(s *scope, handle uint64) (*imageEntry, int32) {
	return lookupImageResourceFor(s.inst, s.lifecycle, handle)
}

func lookupImageResourceFor(inst *Instance, lifecycle uint64, handle uint64) (*imageEntry, int32) {
	if handle == 0 {
		return nil, statusInvalidArg
	}
	imageRegistry.mu.Lock()
	entry := imageRegistry.byHandle[handle]
	imageRegistry.mu.Unlock()
	if entry == nil || entry.inst != inst || entry.gen != lifecycle {
		return nil, statusStaleCtx
	}
	return entry, statusOK
}

// releaseImageResources drops every image resource owned by inst. Disable
// calls it before the slot's generation moves, so old handles can never name
// a resource again.
func releaseImageResources(inst *Instance) {
	imageRegistry.mu.Lock()
	for handle, entry := range imageRegistry.byHandle {
		if entry.inst == inst {
			delete(imageRegistry.byHandle, handle)
			entry.img.Release()
		}
	}
	imageRegistry.mu.Unlock()
}

// apiImageRegister registers an image from bytes or a path as a resource of
// the current slot generation and writes its opaque handle through out.
func apiImageRegister(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	kind, strPtr, code := readImageRegisterArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	var img *Image
	var err error
	switch kind {
	case imageKindBytes:
		data, code := readBytesSpan(strPtr)
		if code != statusOK {
			if code == statusLimit {
				stats.rejectedLimit.Add(1)
			} else {
				stats.rejectedInvalid.Add(1)
			}
			return code
		}
		img, err = NewImage(data)
	case imageKindPath:
		path, code := readStr(strPtr, s)
		if code != statusOK {
			return code
		}
		if len(path) > maxImagePathBytes {
			stats.rejectedLimit.Add(1)
			return statusLimit
		}
		img, err = LoadImage(path)
	}
	if err != nil {
		if errors.Is(err, errImageTooLarge) {
			stats.rejectedLimit.Add(1)
			return statusLimit
		}
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	handle, code := registerImageResource(s, img)
	if code != statusOK {
		if code == statusLimit {
			stats.rejectedLimit.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	*(*uint64)(out) = handle
	stats.imageRegister.Add(1)
	return statusOK
}

// readImageRegisterArgs validates a full VivaImageRegisterArgs and returns its
// kind and borrowed data pointer.
func readImageRegisterArgs(ptr unsafe.Pointer) (uint32, unsafe.Pointer, int32) {
	if ptr == nil {
		return 0, nil, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaImageRegisterArgs || size > maxArgsSize {
		return 0, nil, statusInvalidArg
	}
	kind := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaImageRegisterArgsKind))
	if kind > imageKindMax {
		return 0, nil, statusInvalidArg
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaImageRegisterArgsData))
	return kind, data, statusOK
}

// readBytesSpan copies a non-UTF-8 byte span, bounded by maxImageBytes.
func readBytesSpan(ptr unsafe.Pointer) ([]byte, int32) {
	if ptr == nil {
		return nil, statusInvalidArg
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	n := int(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen)))
	if n <= 0 {
		return nil, statusInvalidArg
	}
	if n > maxImageBytes {
		return nil, statusLimit
	}
	if data == nil {
		return nil, statusInvalidArg
	}
	return append([]byte(nil), unsafe.Slice((*byte)(data), n)...), statusOK
}

// apiImage declares an Image from a live resource handle.
func apiImage(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	draw, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	handle, code := readImageHandleArgs(argsPtr, abiSizeVivaImageArgs, abiOffsetVivaImageArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	entry, code := lookupImageResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	if code = s.declareKeyless(); code != statusOK {
		return code
	}
	box := ui.Image(entry.img.Bitmap())
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)
	stats.image.Add(1)
	return statusOK
}

// apiImageRelease retires a live resource handle of the current slot
// generation. Using or releasing it again is stale.
func apiImageRelease(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	handle, code := readImageHandleArgs(argsPtr, abiSizeVivaImageReleaseArgs, abiOffsetVivaImageReleaseArgsHandle)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	entry, code := lookupImageResource(s, handle)
	if code != statusOK {
		if code == statusStaleCtx {
			stats.rejectedStale.Add(1)
		} else {
			stats.rejectedInvalid.Add(1)
		}
		return code
	}
	imageRegistry.mu.Lock()
	if current := imageRegistry.byHandle[handle]; current == entry {
		delete(imageRegistry.byHandle, handle)
	}
	imageRegistry.mu.Unlock()
	entry.img.Release()
	stats.imageRelease.Add(1)
	return statusOK
}

// readImageHandleArgs validates a full VivaImageArgs or VivaImageReleaseArgs
// and returns its handle.
func readImageHandleArgs(ptr unsafe.Pointer, wantSize, handleOffset uint32) (uint64, int32) {
	if ptr == nil {
		return 0, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < wantSize || size > maxArgsSize {
		return 0, statusInvalidArg
	}
	return *(*uint64)(unsafe.Add(ptr, handleOffset)), statusOK
}
