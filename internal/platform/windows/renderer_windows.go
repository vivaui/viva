package windows

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// rectangleInstance is one instance: bounds, color and style, then a triangle's
// colors at its second and third corner.
type rectangleInstance struct{ Bounds, Color, Style, Shade1, Shade2 [4]float32 }

const rectangleInstanceBytes = 80

type bufferDesc struct{ Bytes, Usage, Bind, CPU, Misc, Stride uint32 }
type textureDesc struct{ Width, Height, Mips, Array, Format, Samples, Quality, Usage, Bind, CPU, Misc uint32 }
type resourceData struct {
	Data              unsafe.Pointer
	Pitch, SlicePitch uint32
}
type resourceViewDesc struct {
	Format, Dimension uint32
	Fields            [4]uint32
}
type swapChainDesc1 struct {
	Width, Height, Format, Stereo uint32
	Samples, Quality              uint32
	Usage, Buffers                uint32
	Scaling, SwapEffect           uint32
	AlphaMode, Flags              uint32
}
type renderBlend struct {
	Enabled                                                                       int32
	Source, Destination, Operation, SourceAlpha, DestinationAlpha, AlphaOperation uint32
	Mask                                                                          uint8
	Padding                                                                       [3]byte
}
type blendDesc struct {
	Coverage, Independent int32
	Targets               [8]renderBlend
}
type rasterDesc struct {
	Fill, Cull                             uint32
	Front, Bias                            int32
	Clamp, Slope                           float32
	DepthClip, Scissor, Multisample, Lines int32
}
type samplerDesc struct {
	Filter, AddressU, AddressV, AddressW uint32
	Bias                                 float32
	Anisotropy, Comparison               uint32
	Border                               [4]float32
	MinLOD, MaxLOD                       float32
}
type viewport struct{ X, Y, Width, Height, MinDepth, MaxDepth float32 }

// scissorRect is a D3D11_RECT: left, top, right and bottom in target pixels.
type scissorRect struct{ Left, Top, Right, Bottom int32 }

// labelScissor is the part of the width by height target a label may paint:
// all of it, or the label's quad bounds and clip, given in logical pixels, when
// warped or cut partway by a canvas clip. visible is false when nothing is left.
func labelScissor(label platform.TextLabel, scale float32, width, height int) (rect scissorRect, visible bool) {
	left, top := int64(0), int64(0)
	right, bottom := int64(width), int64(height)
	if label.HasQuad {
		minX, maxX := label.Quad[0].X, label.Quad[0].X
		minY, maxY := label.Quad[0].Y, label.Quad[0].Y
		for i := 1; i < 4; i++ {
			minX = min(minX, label.Quad[i].X)
			maxX = max(maxX, label.Quad[i].X)
			minY = min(minY, label.Quad[i].Y)
			maxY = max(maxY, label.Quad[i].Y)
		}
		left = max(int64(math.Floor(float64(minX*scale))), left)
		top = max(int64(math.Floor(float64(minY*scale))), top)
		right = min(int64(math.Ceil(float64(maxX*scale))), right)
		bottom = min(int64(math.Ceil(float64(maxY*scale))), bottom)
	}
	if label.Clipped {
		left = max(int64(math.Floor(float64(label.Clip.X*scale))), left)
		top = max(int64(math.Floor(float64(label.Clip.Y*scale))), top)
		right = min(int64(math.Ceil(float64((label.Clip.X+label.Clip.Width)*scale))), right)
		bottom = min(int64(math.Ceil(float64((label.Clip.Y+label.Clip.Height)*scale))), bottom)
	}
	if right <= left || bottom <= top {
		return scissorRect{}, false
	}
	return scissorRect{Left: int32(left), Top: int32(top), Right: int32(right), Bottom: int32(bottom)}, true
}

func quadArea2(first, second, third gfx.Point) float64 {
	return (float64(second.X)-float64(first.X))*(float64(third.Y)-float64(first.Y)) -
		(float64(second.Y)-float64(first.Y))*(float64(third.X)-float64(first.X))
}

// quadTextFrame packs a warped label's corners, UVs, tints, and diagonal
// choice matching label_geometry.h:16-33 and gfx.Quad.
func quadTextFrame(label platform.TextLabel) (mode uint32, quad [4][4]float32, tint [4][4]float32) {
	mode = 2
	if quadArea2(label.Quad[0], label.Quad[1], label.Quad[2])*quadArea2(label.Quad[1], label.Quad[3], label.Quad[2]) < 0 {
		mode = 3
	}
	for i := range 4 {
		quad[i] = [4]float32{label.Quad[i].X, label.Quad[i].Y, float32(i & 1), float32(i >> 1)}
		c := label.Tint[i]
		tint[i] = [4]float32{float32(c.Red), float32(c.Green), float32(c.Blue), float32(c.Alpha)}
	}
	return mode, quad, tint
}

type box struct{ Left, Top, Front, Right, Bottom, Back uint32 }
type frameConstants struct {
	Width, Height  float32
	InstanceOffset uint32
	// TextMode is 0 for a label texture that is premultiplied color, 1 for one that
	// holds the coverage of ClearType text per channel, blended with TextColor,
	// 2 for a warped quad with diagonal (0,1,2)/(1,3,2), and 3 for a warped quad
	// with flipped diagonal (0,1,3)/(0,3,2).
	TextMode  uint32
	Bounds    [4]float32
	TextColor [4]float32
	// TextShape is the label's box size and its image corner radius and fade
	// (xy size, z radius, w fade).
	TextShape [4]float32
	PixelSize float32
	Padding   [3]float32
	// TextQuad holds (pixelX, pixelY, u, v) for corners (TL, TR, BL, BR).
	TextQuad [4][4]float32
	// TextTint holds straight RGBA tint for corners (TL, TR, BL, BR).
	TextTint [4][4]float32
}

type compositingBatchKind uint8

const (
	compositeRectangles compositingBatchKind = iota + 1
	compositeText
)

type compositingBatch struct {
	Kind         compositingBatchKind
	Layer        uint16
	Clipped      bool
	Clip         scene.Rect
	First, Count int
}

// rectangleScissor is the part of the width by height target a rectangle batch
// may paint: all of it, or the batch's clip, given in logical pixels, rounded to
// the nearest pixel boundary. visible is false when the clip leaves no pixel.
func rectangleScissor(batch compositingBatch, scale float32, width, height int) (rect scissorRect, visible bool) {
	if !batch.Clipped {
		return scissorRect{Right: int32(width), Bottom: int32(height)}, true
	}
	scissor, visible := render.ScissorOf(batch.Clip, scale, width, height)
	if !visible {
		return scissorRect{}, false
	}
	return scissorRect{Left: int32(scissor.Left), Top: int32(scissor.Top), Right: int32(scissor.Right), Bottom: int32(scissor.Bottom)}, true
}

type renderer struct {
	drawScratch drawScratch // what draw hands Direct3D by address
	compositionState
	// software says the device is WARP, Microsoft's software rasterizer, rather
	// than the display driver, when the driver could not be used or was skipped.
	software                                                     bool
	window, device, context, swap, target                        uintptr
	device1                                                      uintptr // ID3D11Device1, for opening shared textures
	rectangleVertex, rectangleFragment, textVertex, textFragment uintptr
	buffer, view, constants, blend, textBlend, raster, sampler   uintptr
	direct                                                       *directRasterizer // the offscreen renderer's own; windows share one, see text_share_windows.go
	upload                                                       uintptr
	uploadCapacity                                               int
	lowMemoryUploads                                             bool
	instances                                                    []rectangleInstance
	// rectangles is the retained shape list in the same slots as instances,
	// keeping every field so an update can tell which pixels changed.
	rectangles                []render.Rectangle
	rectangleBatches          []render.Batch
	labels                    []labelTexture
	labelOrder                []int
	labelFrame                []int // slot of each label in the last frame's order
	labelNextFrame            []int
	labelIdentities           map[gfx.TextIdentity]int
	labelNextIdentities       map[gfx.TextIdentity]int
	labelUsed                 []bool
	labelFree                 []int
	labelPictures             labelPictureCache
	textGeneration            uint32
	noLabelPictures           bool
	compositingBatches        []compositingBatch
	color                     platform.Color
	capacity, width, height   int
	bufferWidth, bufferHeight int
	// damage is the part of the target that changed since the last draw, in
	// device pixels at drawnScale; fullDamage says the next draw repaints it all.
	// presentDamage is what the last draw repainted, for the present's dirty rects.
	damage          raster.Region
	rectangleDamage raster.RectangleDamage
	presentDamage   raster.Region
	fullDamage      bool
	drawnWidth      int
	drawnHeight     int
	drawnScale      float32
	drawnClear      [4]float32
	// labelPrevious is the previous frame's label slot order, kept to notice
	// labels whose painting order changed.
	labelPrevious []int
	// clearBuffer is a one-instance structured buffer the rectangle pipeline
	// draws with the clear color to clear a damaged rectangle without clearing
	// the whole target.
	clearBuffer, clearView uintptr
	// border is the inner window border drawn over the scene when the system
	// cannot color a custom-titlebar window's own frame (Windows 10).
	border struct {
		visible bool
		color   [4]float32
	}
	// borderBuffer and borderView hold the four edge instances of that border,
	// and borderInstances their CPU copy.
	borderBuffer, borderView uintptr
	borderInstances          [windowBorderEdges]rectangleInstance
	// dirtyRects is scratch for the dirty rectangles Present1 hands the system;
	// dirtyRectsDisabled remembers that Present1 refused them.
	dirtyRects                                     []scissorRect
	dirtyRectsDisabled                             bool
	submissions, rebuilds, partials, labelRebuilds uint64
	labelBatches                                   uint64
	grid                                           gridBatch
	// noLabelBatch makes a frame rasterize each changed label on its own, as
	// before the batch path existed. Tests compare the two pixel by pixel.
	noLabelBatch bool
	// shared are the media engine textures opened on this device, by texture
	// ID, and acquired are the ones this frame holds, released at its end.
	// sharedBusy names the textures a frame already failed to acquire, so the
	// frame's other rectangles and labels do not each wait the whole budget
	// again for the same engine.
	shared      map[uint64]*sharedTexture
	sharedBusy  map[uint64]struct{}
	acquired    []*sharedTexture
	frameNumber uint64
	// windowDevice is the shared device the renderer draws with, or zero when it
	// made its own (see device_share_windows.go); joinedText says it counts as a
	// user of the shared text rasterizer.
	windowDevice uintptr
	joinedText   bool
}

var textureIID = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}

func initialUpdate(count int) render.Update { return render.Update{Count: count, Rebuild: true} }

func groupTextLayers(labels []labelTexture, frameOrder, order []int) []int {
	order = append(order[:0], frameOrder...)
	slices.SortStableFunc(order, func(left, right int) int {
		return int(labels[left].label.Layer) - int(labels[right].label.Layer)
	})
	return order
}

// groupCompositingLayers merges the shape batches and the text labels of each
// layer into the order the application painted them. Each label says how many
// shapes were painted before it, so a label may fall between two instances of
// one batch, which then draws in two parts.
func groupCompositingLayers(rectangles []render.Batch, labels []labelTexture, labelOrder []int, batches []compositingBatch) []compositingBatch {
	batches = batches[:0]
	for rectangleIndex, labelIndex := 0, 0; rectangleIndex < len(rectangles) || labelIndex < len(labelOrder); {
		layer := ^uint16(0)
		if rectangleIndex < len(rectangles) {
			layer = rectangles[rectangleIndex].Layer
		}
		if labelIndex < len(labelOrder) && labels[labelOrder[labelIndex]].label.Layer < layer {
			layer = labels[labelOrder[labelIndex]].label.Layer
		}
		batchEnd := rectangleIndex
		for batchEnd < len(rectangles) && rectangles[batchEnd].Layer == layer {
			batchEnd++
		}
		labelEnd := labelIndex
		for labelEnd < len(labelOrder) && labels[labelOrder[labelEnd]].label.Layer == layer {
			labelEnd++
		}
		cursor := 0
		if rectangleIndex < batchEnd {
			cursor = rectangles[rectangleIndex].First
		}
		for rectangleIndex < batchEnd || labelIndex < labelEnd {
			if labelIndex < labelEnd && (rectangleIndex >= batchEnd || int(labels[labelOrder[labelIndex]].label.ShapesBefore) <= cursor) {
				if count := len(batches); count > 0 && batches[count-1].Kind == compositeText &&
					batches[count-1].Layer == layer && batches[count-1].First+batches[count-1].Count == labelIndex {
					batches[count-1].Count++
				} else {
					batches = append(batches, compositingBatch{Kind: compositeText, Layer: layer, First: labelIndex, Count: 1})
				}
				labelIndex++
				continue
			}
			batch := rectangles[rectangleIndex]
			end := batch.First + batch.Count
			first := cursor
			for cursor < end && (labelIndex >= labelEnd || cursor < int(labels[labelOrder[labelIndex]].label.ShapesBefore)) {
				cursor++
			}
			if cursor > first {
				batches = append(batches, compositingBatch{Kind: compositeRectangles, Layer: layer, Clipped: batch.Clipped, Clip: batch.Clip, First: first, Count: cursor - first})
			}
			if cursor == end {
				rectangleIndex++
				if rectangleIndex < batchEnd {
					cursor = rectangles[rectangleIndex].First
				}
			}
		}
	}
	return batches
}

func (renderer *renderer) initialize(window uintptr, color platform.Color) error {
	renderer.window, renderer.color = window, color
	return renderer.createDeviceAndResources(false)
}

// Keep offscreen, composition, ordinary windows and recovery on the same
// driver policy. A forced software run must never touch the hardware device.
func d3dDrivers(software bool) []uintptr {
	if software || os.Getenv("VIVA_SOFTWARE_RENDERING") == "1" {
		return []uintptr{5}
	}
	return []uintptr{1, 5} // D3D_DRIVER_TYPE_HARDWARE, then WARP
}

// createDeviceAndResources makes the Direct3D device, the window's swap chain and
// everything drawn with them. It tries the GPU and then the software device
// (WARP), or only the software one when software is set.
func (renderer *renderer) createDeviceAndResources(software bool) error {
	if renderer.initializeComposition(software) {
		return nil
	}
	var status uintptr
	var failure error
	for _, driver := range d3dDrivers(software) {
		status = renderer.acquireWindowDevice(driver)
		if err := hresult(status); err != nil {
			failure = err
			continue
		}
		if err := renderer.createWindowSwapChain(); err != nil {
			failure = err
			release(&renderer.swap)
			renderer.releaseWindowDevice()
			continue
		}
		err := renderer.createResourcesWithFallback()
		if err == nil {
			renderer.describeDevice()
		}
		return err
	}
	if failure == nil {
		failure = fmt.Errorf("no Direct3D driver type was tried")
	}
	return fmt.Errorf("create D3D11 device and swap chain with available drivers: %w: %w", platform.ErrNoGraphics, failure)
}

// createWindowSwapChain keeps the previous frame at its native size between
// live resize ticks. DXGI fills newly exposed pixels with the renderer background.
func (renderer *renderer) createWindowSwapChain() error {
	var factory uintptr
	status, _, _ := createDXGIFactory.Call(uintptr(unsafe.Pointer(&factory2IID)), uintptr(unsafe.Pointer(&factory)))
	if err := hresult(status); err != nil {
		return fmt.Errorf("create DXGI factory: %w", err)
	}
	defer release(&factory)
	description := swapChainDesc1{
		Format: 87, Samples: 1, Usage: 0x20, Buffers: 2,
		Scaling: 1, SwapEffect: 3, // DXGI_SCALING_NONE, DXGI_SWAP_EFFECT_FLIP_SEQUENTIAL
	}
	// IDXGIFactory2::CreateSwapChainForHwnd.
	status = comCall6(factory, 15, renderer.device, renderer.window, uintptr(unsafe.Pointer(&description)), 0, 0, uintptr(unsafe.Pointer(&renderer.swap)))
	if err := hresult(status); err != nil {
		return fmt.Errorf("create swap chain for window: %w", err)
	}
	// IDXGISwapChain1::SetBackgroundColor is slot 25 (GetDesc1 is 18, GetHwnd 20,
	// Present1 22, IsTemporaryMonoSupported 23, GetRestrictToOutput 24). The color
	// only fills pixels a resize exposes, so its HRESULT is ignored: a failure must
	// not fail device creation for hardware and WARP alike.
	background := [4]float32{float32(renderer.color.Red), float32(renderer.color.Green), float32(renderer.color.Blue), float32(renderer.color.Alpha)}
	comCall1(renderer.swap, 25, uintptr(unsafe.Pointer(&background)))
	return nil
}

// createResources builds the shaders, constant buffer and pipeline state both
// the window and the offscreen path draw with, on the already created device.
func (renderer *renderer) createResources() error {
	var status uintptr
	for index, shader := range [...]struct {
		Code        []byte
		Destination *uintptr
	}{{rectangleVertexCode, &renderer.rectangleVertex}, {rectangleFragmentCode, &renderer.rectangleFragment}, {textVertexCode, &renderer.textVertex}, {textFragmentCode, &renderer.textFragment}} {
		code := shader.Code
		method := 12
		if index%2 != 0 {
			method = 15
		}
		status = comCall4(renderer.device, method, uintptr(unsafe.Pointer(&code[0])), uintptr(len(code)), 0, uintptr(unsafe.Pointer(shader.Destination)))
		if err := hresult(status); err != nil {
			return fmt.Errorf("create shader %d: %w", index, err)
		}
	}
	buffer := bufferDesc{Bytes: uint32(unsafe.Sizeof(frameConstants{})), Bind: 4}
	buffer.Usage, buffer.CPU = renderer.mutableResourceUsage()
	if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&buffer)), 0, uintptr(unsafe.Pointer(&renderer.constants)))); err != nil {
		err = fmt.Errorf("create frame constants: %w", err)
		if renderer.lowMemoryUploads {
			return lowMemoryUploadError(err)
		}
		return err
	}
	blending := blendDesc{}
	blending.Targets[0] = renderBlend{Enabled: 1, Source: 2, Destination: 6, Operation: 1, SourceAlpha: 2, DestinationAlpha: 6, AlphaOperation: 1, Mask: 15}
	if err := hresult(comCall2(renderer.device, 20, uintptr(unsafe.Pointer(&blending)), uintptr(unsafe.Pointer(&renderer.blend)))); err != nil {
		return err
	}
	// Text is blended per channel: the second output of the text shader is the factor
	// that keeps the background (dual-source blending, SRC1 = 16..19 in D3D11_BLEND).
	textBlending := blendDesc{}
	textBlending.Targets[0] = renderBlend{Enabled: 1, Source: 2, Destination: 17, Operation: 1, SourceAlpha: 2, DestinationAlpha: 19, AlphaOperation: 1, Mask: 15}
	if err := hresult(comCall2(renderer.device, 20, uintptr(unsafe.Pointer(&textBlending)), uintptr(unsafe.Pointer(&renderer.textBlend)))); err != nil {
		return err
	}
	raster := rasterDesc{Fill: 3, Cull: 1, DepthClip: 1, Scissor: 1}
	if err := hresult(comCall2(renderer.device, 22, uintptr(unsafe.Pointer(&raster)), uintptr(unsafe.Pointer(&renderer.raster)))); err != nil {
		return err
	}
	sampler := samplerDesc{Filter: 0x15, AddressU: 3, AddressV: 3, AddressW: 3, MaxLOD: math.MaxFloat32}
	if err := hresult(comCall2(renderer.device, 23, uintptr(unsafe.Pointer(&sampler)), uintptr(unsafe.Pointer(&renderer.sampler)))); err != nil {
		return err
	}
	// The 11.1 interface opens textures a media engine shares by handle; a
	// device without it draws every frame except video.
	var device1 uintptr
	if hresult(comCall2(renderer.device, 0, uintptr(unsafe.Pointer(&iidDevice1)), uintptr(unsafe.Pointer(&device1)))) == nil {
		renderer.device1 = device1
	}
	renderer.publishAdapterLUID()
	return nil
}

// createResourcesWithFallback retries pipeline creation with default uploads
// when a device accepts the requested shaders but rejects a dynamic resource.
// The device-loss path remains responsible for recreating a removed device.
func (renderer *renderer) createResourcesWithFallback() error {
	err := renderer.createResources()
	if err == nil || !errors.Is(err, errLowMemoryUpload) || renderer.deviceLost() {
		return err
	}
	renderer.lowMemoryUploads = false
	renderer.releasePipelineResources()
	return renderer.createResources()
}

func (renderer *renderer) releasePipelineResources() {
	for _, object := range [...]*uintptr{&renderer.device1, &renderer.constants, &renderer.blend, &renderer.textBlend, &renderer.raster, &renderer.sampler, &renderer.rectangleVertex, &renderer.rectangleFragment, &renderer.textVertex, &renderer.textFragment} {
		release(object)
	}
}

// storeRectangles copies the changed instances and their geometry, records the
// pixels their old and new shapes cover as damage, then regroups the batches.
// It returns the range of instances to upload.
func (renderer *renderer) storeRectangles(frame platform.Frame) (first, count int, err error) {
	update := frame.Update
	oldLength, newLength := len(renderer.rectangles), len(frame.Rectangles)
	if update.First < 0 || update.Count < 0 || update.First > len(frame.Rectangles) || update.Count > len(frame.Rectangles)-update.First {
		return 0, 0, fmt.Errorf("windows: invalid rectangle update")
	}
	if update.Rebuild {
		renderer.markDamageAll()
	} else {
		if newLength > oldLength {
			if update.First > oldLength || update.First+update.Count != newLength {
				return 0, 0, fmt.Errorf("windows: rectangle count grew outside a suffix update")
			}
		} else if newLength < oldLength {
			if !update.Shrink || update.First > newLength || update.First+update.Count != newLength {
				return 0, 0, fmt.Errorf("windows: rectangle count shrank outside a suffix update")
			}
		}
		if renderer.damageReady() {
			scale := renderer.drawnScale
			if newLength != oldLength || update.First+update.Count == newLength {
				// A suffix update may insert or remove a shape in the middle of the
				// list, shifting every slot after it. Match the suffixes by scene ID
				// so only shapes that were added, removed or changed damage pixels.
				renderer.rectangleDamage.AddSuffix(&renderer.damage, renderer.rectangles[update.First:], frame.Rectangles[update.First:], scale)
			} else {
				for index := update.First; index < update.First+update.Count; index++ {
					if renderer.rectangles[index] != frame.Rectangles[index] {
						renderer.rectangleDamage.AddChanged(&renderer.damage, &renderer.rectangles[index], &frame.Rectangles[index], scale)
					}
				}
			}
		}
	}
	if update.Rebuild {
		if newLength < len(renderer.instances) {
			clear(renderer.instances[newLength:])
			clear(renderer.rectangles[newLength:])
		}
		if cap(renderer.instances) < newLength {
			renderer.instances = make([]rectangleInstance, newLength)
		} else {
			renderer.instances = renderer.instances[:newLength]
		}
		if cap(renderer.rectangles) < newLength {
			renderer.rectangles = make([]render.Rectangle, newLength)
		} else {
			renderer.rectangles = renderer.rectangles[:newLength]
		}
	} else if oldLength < newLength {
		// A pure append grows the retained store. The update range is the new
		// tail, so existing instances keep their slots.
		if cap(renderer.instances) < newLength {
			next := make([]rectangleInstance, newLength)
			copy(next, renderer.instances)
			renderer.instances = next
			nextRectangles := make([]render.Rectangle, newLength)
			copy(nextRectangles, renderer.rectangles)
			renderer.rectangles = nextRectangles
		} else {
			renderer.instances = renderer.instances[:newLength]
			clear(renderer.instances[oldLength:])
			renderer.rectangles = renderer.rectangles[:newLength]
			clear(renderer.rectangles[oldLength:])
		}
	} else if oldLength > newLength {
		renderer.instances = renderer.instances[:newLength]
		renderer.rectangles = renderer.rectangles[:newLength]
	}
	first, count = update.First, update.Count
	if update.Rebuild {
		first, count = 0, newLength
		renderer.rebuilds++
	} else {
		renderer.partials++
	}
	for index := first; index < first+count; index++ {
		renderer.instances[index] = makeRectangleInstance(frame.Rectangles[index])
		renderer.rectangles[index] = frame.Rectangles[index]
	}
	renderer.rectangleBatches = render.GroupBatches(renderer.rectangleBatches, renderer.rectangles)
	return first, count, nil
}

func (renderer *renderer) apply(frame platform.Frame) error {
	err := renderer.applyOnce(frame)
	if err == nil || !errors.Is(err, errLowMemoryUpload) || renderer.deviceLost() {
		return err
	}
	if err := renderer.disableLowMemoryUploads(); err != nil {
		return err
	}
	return renderer.applyOnce(frame)
}

func (renderer *renderer) applyOnce(frame platform.Frame) error {
	compositingChanged := false
	update := frame.Update
	if !update.Empty() {
		first, count, err := renderer.storeRectangles(frame)
		if err != nil {
			return err
		}
		compositingChanged = true
		if len(renderer.instances) > renderer.capacity {
			if err := renderer.growInstanceBuffer(max(len(renderer.instances), renderer.capacity*2)); err != nil {
				return err
			}
			first, count = 0, len(renderer.instances)
		}
		if count > 0 {
			if err := renderer.uploadInstances(first, count); err != nil {
				return err
			}
		}
	}
	if frame.TextLabels != nil {
		renderer.storeLabels(frame.TextLabels)
		compositingChanged = true
	}
	if compositingChanged {
		renderer.compositingBatches = groupCompositingLayers(renderer.rectangleBatches, renderer.labels, renderer.labelOrder, renderer.compositingBatches)
	}
	return nil
}

// storeLabels updates the retained text pictures for one frame. A label with a
// stable identity keeps its slot when it moves in the paint list, so scrolling a
// terminal reuses every row that stays visible instead of rasterizing the
// whole screen again. Labels without an identity keep the old positional match.
// Slots no label uses this frame are closed and made available to later labels.
// The pixels of every label whose place, appearance or painting order changed
// are added to the damage.
func (renderer *renderer) storeLabels(labels []platform.TextLabel) {
	oldSlotCount := len(renderer.labels)
	renderer.labelPrevious = append(renderer.labelPrevious[:0], renderer.labelFrame...)
	if len(renderer.labelUsed) < len(renderer.labels) {
		renderer.labelUsed = append(renderer.labelUsed, make([]bool, len(renderer.labels)-len(renderer.labelUsed))...)
	} else {
		renderer.labelUsed = renderer.labelUsed[:len(renderer.labels)]
	}
	clear(renderer.labelUsed)
	if renderer.labelIdentities == nil {
		renderer.labelIdentities = make(map[gfx.TextIdentity]int)
		renderer.labelNextIdentities = make(map[gfx.TextIdentity]int)
	}
	clear(renderer.labelNextIdentities)
	renderer.labelNextFrame = renderer.labelNextFrame[:0]
	for index, label := range labels {
		slot := -1
		if !label.Identity.IsZero() {
			if previous, ok := renderer.labelIdentities[label.Identity]; ok && !renderer.labelUsed[previous] && renderer.labels[previous].label.Identity == label.Identity {
				slot = previous
			}
		} else if index < len(renderer.labelFrame) {
			// A label with no identity may still occupy the same place in the
			// frame as it did last time, which is the old reuse rule.
			previous := renderer.labelFrame[index]
			if previous >= 0 && !renderer.labelUsed[previous] && renderer.labels[previous].label.Identity.IsZero() {
				slot = previous
			}
		}
		if slot < 0 {
			slot = renderer.newLabelSlot()
		}
		slotLabel := &renderer.labels[slot]
		previous := slotLabel.label
		// Compare before update: update appends the new runs into the slot's
		// own slice, which previous.Runs shares.
		if renderer.damageReady() && labelPaintsChanged(previous, label) {
			renderer.addLabelDamage(&previous, &label)
		}
		slotLabel.update(label)
		renderer.labelUsed[slot] = true
		renderer.labelNextFrame = append(renderer.labelNextFrame, slot)
		if !label.Identity.IsZero() {
			if _, duplicate := renderer.labelNextIdentities[label.Identity]; !duplicate {
				renderer.labelNextIdentities[label.Identity] = slot
			}
		}
	}
	renderer.labelFree = renderer.labelFree[:0]
	for slot := range renderer.labels {
		if !renderer.labelUsed[slot] {
			if renderer.damageReady() && slot < oldSlotCount {
				renderer.addLabelDamage(&renderer.labels[slot].label)
			}
			renderer.labels[slot].close()
			renderer.labelFree = append(renderer.labelFree, slot)
		}
	}
	renderer.labelFrame, renderer.labelNextFrame = renderer.labelNextFrame, renderer.labelFrame
	renderer.labelIdentities, renderer.labelNextIdentities = renderer.labelNextIdentities, renderer.labelIdentities
	clear(renderer.labelNextIdentities)
	renderer.labelOrder = groupTextLayers(renderer.labels, renderer.labelFrame, renderer.labelOrder)
	if renderer.damageReady() && renderer.labelOrderChanged(oldSlotCount) {
		// Existing labels changed their relative painting order: repaint them
		// all, since any overlap composites differently now.
		for _, slot := range renderer.labelFrame {
			renderer.addLabelDamage(&renderer.labels[slot].label)
		}
	}
}

// newLabelSlot returns a label slot no label in this frame uses: a closed one
// from the free list, or a new one.
func (renderer *renderer) newLabelSlot() int {
	if count := len(renderer.labelFree); count > 0 {
		slot := renderer.labelFree[count-1]
		renderer.labelFree = renderer.labelFree[:count-1]
		return slot
	}
	slot := len(renderer.labels)
	renderer.labels = append(renderer.labels, labelTexture{})
	renderer.labelUsed = append(renderer.labelUsed, false)
	return slot
}

// growInstanceBuffer replaces the GPU buffer of rectangle instances by one that
// holds capacity of them. It is empty: the caller uploads what it holds.
func (renderer *renderer) growInstanceBuffer(capacity int) error {
	release(&renderer.view)
	release(&renderer.buffer)
	if capacity > int(^uint32(0))/rectangleInstanceBytes {
		return fmt.Errorf("windows: rectangle buffer exceeds device limit")
	}
	description := bufferDesc{Bytes: uint32(capacity * rectangleInstanceBytes), Bind: 8, Misc: 0x40, Stride: rectangleInstanceBytes}
	if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&renderer.buffer)))); err != nil {
		return err
	}
	view := resourceViewDesc{Dimension: 1, Fields: [4]uint32{0, uint32(capacity)}}
	if err := hresult(comCall3(renderer.device, 7, renderer.buffer, uintptr(unsafe.Pointer(&view)), uintptr(unsafe.Pointer(&renderer.view)))); err != nil {
		return err
	}
	renderer.capacity = capacity
	return nil
}

func makeRectangleInstance(rectangle render.Rectangle) rectangleInstance {
	instance := rectangleInstance{
		Bounds: [4]float32{rectangle.Bounds.X, rectangle.Bounds.Y, rectangle.Bounds.Width, rectangle.Bounds.Height},
		Color:  [4]float32{rectangle.Color.Red, rectangle.Color.Green, rectangle.Color.Blue, rectangle.Color.Alpha},
		Style:  [4]float32{rectangle.Radius},
	}
	if rectangle.Kind == scene.KindTriangle {
		// Same triangle slot convention as the Metal backend:
		// bounds=(p0, p1), style=(p2.x, layer, p2.y, edgeMask+1).
		instance.Bounds = [4]float32{rectangle.Points[0].X, rectangle.Points[0].Y, rectangle.Points[1].X, rectangle.Points[1].Y}
		marker, shade1, shade2 := platform.PackTriangleCoverage(rectangle)
		instance.Style = [4]float32{rectangle.Points[2].X, float32(rectangle.Layer), rectangle.Points[2].Y, marker}
		instance.Shade1, instance.Shade2 = shade1, shade2
	}
	if rectangle.Kind == scene.KindShadow && (rectangle.Shadow.Blur > 0 || rectangle.Shadow.Inset) {
		// The casting rectangle keeps the slot's bounds and radius; the blur is the
		// third style value and shade1 holds offset, spread and inset (1.0 vs 0.0).
		var inset float32
		if rectangle.Shadow.Inset {
			inset = 1
		}
		instance.Style[2] = rectangle.Shadow.Blur
		instance.Shade1 = [4]float32{rectangle.Shadow.OffsetX, rectangle.Shadow.OffsetY, rectangle.Shadow.Spread, inset}
	}
	return instance
}

func (renderer *renderer) present(width, height int, scale float32) error {
	return renderer.presentWithSync(width, height, scale, 1)
}

// presentWithSync presents with a DXGI sync interval. Modal resize ticks use 0
// because the timer already paces them. HWND chains use DXGI_SCALING_NONE;
// composition chains retain the DXGI-required STRETCH mode without a visual scale.
func (renderer *renderer) presentWithSync(width, height int, scale float32, sync uintptr) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	needResize, targetWidth, targetHeight := swapChainResize(renderer.bufferWidth, renderer.bufferHeight, width, height, renderer.target != 0)
	if needResize {
		comCall3(renderer.context, 33, 0, 0, 0)
		release(&renderer.target)
		comCall0(renderer.context, 111) // Flush outstanding GPU commands before ResizeBuffers
		if err := hresult(comCall5(renderer.swap, 13, 0, uintptr(targetWidth), uintptr(targetHeight), 0, 0)); err != nil {
			return fmt.Errorf("resize swap chain: %w", err)
		}
		var back uintptr
		if err := hresult(comCall3(renderer.swap, 9, 0, uintptr(unsafe.Pointer(&textureIID)), uintptr(unsafe.Pointer(&back)))); err != nil {
			return fmt.Errorf("get swap-chain texture: %w", err)
		}
		status := comCall3(renderer.device, 9, back, 0, uintptr(unsafe.Pointer(&renderer.target)))
		release(&back)
		if err := hresult(status); err != nil {
			return err
		}
		renderer.bufferWidth, renderer.bufferHeight = targetWidth, targetHeight
		// ResizeBuffers leaves the back buffer undefined: paint all of it again.
		renderer.markDamageAll()
	}
	renderer.width, renderer.height = width, height
	for {
		if renderer.dirtyRectsDisabled {
			// Present1 refused dirty rectangles: every present from now on is
			// whole-frame, so each draw must paint the whole target again.
			renderer.markDamageAll()
		}
		if err := renderer.draw(width, height, scale); err != nil {
			return err
		}
		err := renderer.presentBuffer(sync)
		if !errors.Is(err, errPresentDirtyRects) {
			return err
		}
	}
}

// errPresentDirtyRects reports that Present1 refused dirty rectangles; the
// caller paints the whole target and presents it whole instead.
var errPresentDirtyRects = errors.New("windows: Present1 refused dirty rectangles")

// statusOccluded is DXGI_STATUS_OCCLUDED, which Present and Present1 return as
// a success code when the window cannot be seen.
const statusOccluded = 0x087A0001

// presentPlan is how presentBuffer hands the last draw to DXGI.
type presentPlan uint8

const (
	// presentNone: nothing was painted, so the previous frame is still shown.
	presentNone presentPlan = iota
	// presentFull: the whole target was painted, so the whole back buffer may
	// be presented.
	presentFull
	// presentRects: only presentDamage was painted, so Present1 names those
	// rectangles and leaves the rest of the window's surface as it was.
	presentRects
)

// presentPlan decides how to present the last draw. A whole-frame Present
// uploads the entire back buffer, and on the flip-sequential chain the pixels
// outside the rectangles a partial draw repainted still hold older frames, so
// a whole-frame Present is only valid right after the whole target was painted.
func (renderer *renderer) presentPlan() presentPlan {
	rects := renderer.presentDamage.Rects()
	if len(rects) == 0 {
		return presentNone
	}
	whole := render.Scissor{Right: renderer.width, Bottom: renderer.height}
	if len(rects) == 1 && rects[0] == whole {
		return presentFull
	}
	return presentRects
}

// presentBuffer hands the rendered buffer to DXGI. A partial draw passes its
// damage rectangles to Present1, which updates only those rectangles of the
// window's surface. When Present1 refuses them, errPresentDirtyRects asks the
// caller to paint the whole target and present it whole for the rest of the
// session. A frame DXGI reports as occluded was not shown, so the whole target
// is painted again before the next present.
func (renderer *renderer) presentBuffer(sync uintptr) error {
	switch renderer.presentPlan() {
	case presentNone:
		return nil
	case presentFull:
		return renderer.presentWholeFrame(sync)
	}
	rects := renderer.presentDamage.Rects()
	dirty := renderer.dirtyRects[:0]
	for _, box := range rects {
		dirty = append(dirty, scissorRect{Left: int32(box.Left), Top: int32(box.Top), Right: int32(box.Right), Bottom: int32(box.Bottom)})
	}
	renderer.dirtyRects = dirty
	params := presentParameters{DirtyRectsCount: uint32(len(dirty)), DirtyRects: &dirty[0]}
	status := comCall3(renderer.swap, 22, sync, 0, uintptr(unsafe.Pointer(&params)))
	if uint32(status) == statusOccluded {
		renderer.markDamageAll()
		return nil
	}
	if err := hresult(status); err == nil {
		return nil
	} else if renderer.deviceLost() {
		return err
	}
	renderer.dirtyRectsDisabled = true
	renderer.markDamageAll()
	return errPresentDirtyRects
}

// presentWholeFrame presents the whole back buffer, which the caller has just
// painted completely.
func (renderer *renderer) presentWholeFrame(sync uintptr) error {
	status := comCall2(renderer.swap, 8, sync, 0)
	if uint32(status) == statusOccluded {
		renderer.markDamageAll()
		return nil
	}
	return hresult(status)
}

// swapChainResize reports whether a present at width by height must resize the
// swap chain, and to what size: always the client's own. While the window is
// dragged to a new size, the desktop shows the new size once the window
// presents a frame of that size; a larger chain kept to spare reallocations
// made it wait each time, and the drag showed one frame in two.
func swapChainResize(bufferWidth, bufferHeight, width, height int, hasTarget bool) (bool, int, int) {
	if !hasTarget || bufferWidth != width || bufferHeight != height {
		return true, width, height
	}
	return false, bufferWidth, bufferHeight
}

// draw repaints the damaged part of the bound-size render target and paints
// the compositing batches that overlap it. A change covering most of the target
// is painted whole, clearing and painting exactly as before. The window's
// present and the offscreen render share it, so a screenshot is made of the
// pixels the window would show.
func (renderer *renderer) draw(width, height int, scale float32) error {
	if _, ok := renderer.clearInstanceColor(); !ok {
		// The scene shader cannot write this clear color: paint the whole target.
		renderer.markDamageAll()
	}
	damage, changed := renderer.takeDamage(width, height, scale)
	if !changed {
		renderer.presentDamage.Reset()
		return nil
	}
	renderer.presentDamage = damage
	err := renderer.drawOnce(width, height, scale, damage)
	if err == nil || !errors.Is(err, errLowMemoryUpload) || renderer.deviceLost() {
		if err != nil {
			renderer.markDamageAll()
		}
		return err
	}
	if err := renderer.disableLowMemoryUploads(); err != nil {
		renderer.markDamageAll()
		return err
	}
	// Falling back recreated resources and dropped label textures: paint all.
	renderer.markDamageAll()
	damage, _ = renderer.takeDamage(width, height, scale)
	renderer.presentDamage = damage
	if err := renderer.drawOnce(width, height, scale, damage); err != nil {
		renderer.markDamageAll()
		return err
	}
	return nil
}

func (renderer *renderer) drawOnce(width, height int, scale float32, damage raster.Region) error {
	renderer.frameNumber++
	clear(renderer.sharedBusy)
	defer func() {
		renderer.releaseShared()
		renderer.sweepShared(false)
	}()
	// A page that appeared has many labels to draw; draw their pixels in one
	// Direct2D session before any of them is composited.
	if err := renderer.prepareLabels(scale, width); err != nil {
		return err
	}
	rects := damage.Rects()
	if len(rects) == 0 {
		return nil
	}
	// What a draw call is handed by address lives in the renderer, not on the
	// stack: an address converted for a COM call escapes, and would be a heap
	// allocation per draw.
	scratch := &renderer.drawScratch
	whole := len(rects) == 1 && rects[0] == render.Scissor{Right: width, Bottom: height}
	if whole {
		scratch.clear = renderer.clearTargetColor()
		comCall2(renderer.context, 50, renderer.target, uintptr(unsafe.Pointer(&scratch.clear)))
	} else if err := renderer.clearDamage(width, height, scale, rects); err != nil {
		return err
	}
	for _, box := range rects {
		clip := scissorRect{Left: int32(box.Left), Top: int32(box.Top), Right: int32(box.Right), Bottom: int32(box.Bottom)}
		if clip.Right <= clip.Left || clip.Bottom <= clip.Top {
			continue
		}
		if err := renderer.drawScene(width, height, scale, clip); err != nil {
			return err
		}
		if err := renderer.drawWindowBorder(width, height, scale, clip); err != nil {
			return err
		}
	}
	renderer.submissions++
	return nil
}

// drawScene paints every compositing batch clipped to clip, which is one
// damaged rectangle or the whole target. Scissoring is on for every draw: the
// target's bound state is set first and each batch narrows it to its own clip
// and the damage.
func (renderer *renderer) drawScene(width, height int, scale float32, clip scissorRect) error {
	scratch := &renderer.drawScratch
	comCall3(renderer.context, 33, 1, uintptr(unsafe.Pointer(&renderer.target)), 0)
	comCall3(renderer.context, 35, renderer.blend, 0, uintptr(^uint32(0)))
	comCall1(renderer.context, 43, renderer.raster)
	scratch.viewport = viewport{Width: float32(width), Height: float32(height), MaxDepth: 1}
	comCall2(renderer.context, 44, 1, uintptr(unsafe.Pointer(&scratch.viewport)))
	renderer.setScissor(clip)
	comCall1(renderer.context, 24, 4)
	frame := &scratch.frame
	*frame = frameConstants{Width: float32(width) / scale, Height: float32(height) / scale, PixelSize: 1 / scale}
	if err := renderer.writeFrame(frame); err != nil {
		return err
	}
	comCall3(renderer.context, 7, 0, 1, uintptr(unsafe.Pointer(&renderer.constants)))  // the vertex shaders
	comCall3(renderer.context, 16, 0, 1, uintptr(unsafe.Pointer(&renderer.constants))) // the text pixel shader
	boundKind := compositingBatchKind(0)
	current := clip
	var cut scissorRect // the columns of one span of a grid line
	for _, batch := range renderer.compositingBatches {
		switch batch.Kind {
		case compositeRectangles:
			if boundKind != compositeRectangles {
				comCall3(renderer.context, 35, renderer.blend, 0, uintptr(^uint32(0)))
				comCall3(renderer.context, 11, renderer.rectangleVertex, 0, 0)
				comCall3(renderer.context, 9, renderer.rectangleFragment, 0, 0)
				comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&renderer.view)))
				boundKind = compositeRectangles
			}
			scissor, visible := rectangleScissor(batch, scale, width, height)
			if visible {
				scissor, visible = intersectScissor(scissor, clip)
			}
			if !visible {
				continue
			}
			if scissor != current {
				renderer.setScissor(scissor)
				current = scissor
			}
			frame.InstanceOffset = uint32(batch.First)
			if err := renderer.writeFrame(frame); err != nil {
				return err
			}
			comCall4(renderer.context, 21, 6, uintptr(batch.Count), 0, uintptr(batch.First))
		case compositeText:
			if boundKind != compositeText {
				comCall3(renderer.context, 35, renderer.textBlend, 0, uintptr(^uint32(0)))
				comCall3(renderer.context, 11, renderer.textVertex, 0, 0)
				comCall3(renderer.context, 9, renderer.textFragment, 0, 0)
				comCall3(renderer.context, 10, 0, 1, uintptr(unsafe.Pointer(&renderer.sampler)))
				boundKind = compositeText
			}
			for labelOffset := batch.First; labelOffset < batch.First+batch.Count; labelOffset++ {
				index := renderer.labelOrder[labelOffset]
				label := &renderer.labels[index]
				if label.label.TextureID != 0 {
					if err := renderer.drawSharedTexture(label, scale, width, height, frame, &current, clip); err != nil {
						return err
					}
					continue
				}
				if label.label.Width <= 0 || label.label.Height <= 0 || label.label.Value == "" && len(label.label.Bitmap) == 0 {
					// Nothing to draw: a texture kept from the text it had is not needed.
					label.dropTexture()
					continue
				}
				skip, windowWidth, shown := label.window(scale, width)
				if !shown {
					label.close()
					continue
				}
				if renderer.needsRaster(label, scale, skip, windowWidth) {
					if err := renderer.rasterize(label, scale, width); err != nil {
						return fmt.Errorf("rasterize label %d: %w", index, err)
					}
				}
				scissor, visible := labelScissor(label.label, scale, width, height)
				if visible {
					scissor, visible = intersectScissor(scissor, clip)
				}
				if !visible {
					continue
				}
				frame.Bounds = label.quad(scale)
				frame.TextShape = [4]float32{float32(label.label.Width), float32(label.label.Height), label.label.ImageRadius, label.label.ImageFade}
				frame.TextMode = 0
				if label.label.HasQuad {
					// A warped label's quad is not its box: a rounded mask has no
					// meaning on it, and ClearType LCD subpixel blending is disabled.
					frame.TextShape[2] = 0
					frame.TextMode, frame.TextQuad, frame.TextTint = quadTextFrame(label.label)
				} else if label.lcd {
					frame.TextMode = 1
					frame.TextColor = [4]float32{float32(label.label.Color.Red), float32(label.label.Color.Green), float32(label.label.Color.Blue), float32(label.label.Color.Alpha)}
				} else if label.label.HasImageTint {
					t := label.label.ImageTint
					frame.TextColor = [4]float32{t.Red, t.Green, t.Blue, t.Alpha}
				} else {
					frame.TextColor = [4]float32{1, 1, 1, 1}
				}
				comCall3(renderer.context, 8, 1, 1, uintptr(unsafe.Pointer(&label.view)))
				if label.label.HasQuad || len(label.spans) == 0 {
					if err := renderer.writeFrame(frame); err != nil {
						return err
					}
					if scissor != current {
						renderer.setScissor(scissor)
						current = scissor
					}
					comCall2(renderer.context, 13, 6, 0)
					continue
				}
				// A grid line has a color per run: its coverage is drawn once for each, cut to the
				// columns of the run, which count from the texture's left edge.
				origin, _ := label.pixelOrigin(scale)
				origin += label.skip
				for _, span := range label.spans {
					cut = scissor
					cut.Left, cut.Right = max(cut.Left, int32(origin+span.left)), min(cut.Right, int32(origin+span.right))
					if cut.Right <= cut.Left {
						continue
					}
					frame.TextColor = [4]float32{span.color.R, span.color.G, span.color.B, span.color.A}
					if err := renderer.writeFrame(frame); err != nil {
						return err
					}
					if cut != current {
						renderer.setScissor(cut)
						current = cut
					}
					comCall2(renderer.context, 13, 6, 0)
				}
			}
		}
	}
	// Unbind both the label texture and the rectangle instance SRV at frame end.
	// Older WARP runtimes (Windows Server 2012/2016) can drop the VS SRV across
	// flip-model Present while the D3D11 runtime state filter still considers the
	// same pointer bound, causing subsequent frames that reuse renderer.view to
	// read zeros for every rectangle and path.
	scratch.empty = 0
	comCall3(renderer.context, 8, 1, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	comCall3(renderer.context, 25, 0, 1, uintptr(unsafe.Pointer(&scratch.empty)))
	return nil
}

// drawScratch holds what draw hands Direct3D by address; see draw.
type drawScratch struct {
	mapped   resourceData
	copyBox  box
	clear    [4]float32
	viewport viewport
	scissor  scissorRect
	frame    frameConstants
	empty    uintptr
}

// setScissor narrows the draws that follow to r.
func (renderer *renderer) setScissor(r scissorRect) {
	renderer.drawScratch.scissor = r
	comCall2(renderer.context, 45, 1, uintptr(unsafe.Pointer(&renderer.drawScratch.scissor)))
}

func (renderer *renderer) close() {
	for index := range renderer.labels {
		renderer.labels[index].close()
	}
	renderer.leaveRasterizer()
	renderer.labels = nil
	renderer.labelOrder = nil
	renderer.labelFrame = nil
	renderer.labelNextFrame = nil
	renderer.labelIdentities = nil
	renderer.labelNextIdentities = nil
	renderer.labelUsed = nil
	renderer.labelFree = nil
	renderer.instances = nil
	renderer.rectangles = nil
	renderer.rectangleBatches = nil
	renderer.compositingBatches = nil
	renderer.releaseDevice()
}

// releaseDevice frees the device and every GPU object made on it: the swap chain,
// the pipeline, the instance buffer and the label textures. What the renderer
// keeps in memory, the instances, the labels and their batches, is left, so a
// device made again can draw the same scene.
func (renderer *renderer) releaseDevice() {
	renderer.releaseShared()
	renderer.sweepShared(true)
	release(&renderer.device1)
	if renderer.context != 0 {
		comCall0(renderer.context, 110)
		comCall0(renderer.context, 111)
	}
	for index := range renderer.labels {
		renderer.labels[index].dropTexture()
	}
	renderer.labelPictures.evict(0)
	renderer.labelPictures = labelPictureCache{}
	renderer.capacity, renderer.width, renderer.height = 0, 0, 0
	renderer.bufferWidth, renderer.bufferHeight = 0, 0
	renderer.releaseComposition()
	release(&renderer.upload)
	renderer.uploadCapacity = 0
	release(&renderer.clearView)
	release(&renderer.clearBuffer)
	release(&renderer.borderView)
	release(&renderer.borderBuffer)
	// The new device's target holds nothing yet: the next draw paints it all.
	renderer.markDamageAll()
	renderer.presentDamage.Reset()
	renderer.drawnWidth, renderer.drawnHeight, renderer.drawnScale = 0, 0, 0
	renderer.drawnClear = [4]float32{}
	for _, object := range [...]*uintptr{&renderer.target, &renderer.swap, &renderer.view, &renderer.buffer, &renderer.constants, &renderer.blend, &renderer.textBlend, &renderer.raster, &renderer.sampler, &renderer.rectangleVertex, &renderer.rectangleFragment, &renderer.textVertex, &renderer.textFragment} {
		release(object)
	}
	renderer.releaseWindowDevice()
}
