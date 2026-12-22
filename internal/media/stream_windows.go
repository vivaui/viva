//go:build windows && (amd64 || arm64)

package media

// An H.264 stream decoder for applications that own a surface instead of a
// file: Media Foundation's synchronous decoder MFT decodes Annex B access units
// on a Direct3D 11 device, and the video processor converts each NV12 picture
// straight into a BGRA texture shared with the window's renderer by an NT
// handle. The picture is never read back to the CPU.
//
// The shared texture is the surface: it is the size the caller gave when the
// decoder opened, and each decoded picture is drawn into the part of it the
// caller names. Two textures rotate so the renderer can read the previous
// picture while the decoder fills the next, with a GPU copy only when the
// picture updates part of the surface.

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// H.264 stream decoder state.
type streamDecoder struct {
	device      uintptr // ID3D11Device
	context     uintptr // ID3D11DeviceContext
	videoDevice uintptr // ID3D11VideoDevice
	videoCtx    uintptr // ID3D11VideoContext
	manager     uintptr // IMFDXGIDeviceManager
	protected   uintptr // ID3D10Multithread
	transform   uintptr // IMFTransform

	inputID, outputID uint32
	providesSamples   bool

	surfaceW, surfaceH int

	codedW, codedH int
	display        streamRect // visible aperture in input texture pixels
	inputW, inputH int        // last NV12 input texture dimensions
	processor      uintptr    // ID3D11VideoProcessor
	enumerator     uintptr    // ID3D11VideoProcessorEnumerator
	procInputW     int
	procInputH     int
	outViews       [2]uintptr // ID3D11VideoProcessorOutputView, one per slot

	slots   [2]frameSlot
	slotOK  bool
	curSlot int
	version uint32
	staging uintptr // ID3D11Texture2D for ReadPixels, made on first use

	mu           sync.Mutex
	closing      atomic.Bool // set by Close before it waits for mu
	closed       bool
	failure      error
	streaming    bool
	needStart    bool
	waitKeyframe bool
	prefix       []byte
	sps, pps     []byte
	annex        []byte
	sampleTime   int64
	pending      map[int64]streamPlacement
	regions      []Rect
}

// Output samples can arrive after a later input. Keep placement and mask
// together under the input timestamp.
type streamPlacement struct {
	dest streamRect
	mask []Rect
}

// streamRect is a half-open rectangle in pixels.
type streamRect struct{ X, Y, Width, Height int }

func (r streamRect) empty() bool { return r.Width <= 0 || r.Height <= 0 }

// unionStreamRect returns the bounding rectangle of a and b.
func unionStreamRect(a, b streamRect) streamRect {
	if a.empty() {
		return b
	}
	if b.empty() {
		return a
	}
	left := min(a.X, b.X)
	top := min(a.Y, b.Y)
	right := max(a.X+a.Width, b.X+b.Width)
	bottom := max(a.Y+a.Height, b.Y+b.Height)
	return streamRect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// Media Foundation COM slots not already named by mf_windows.go.
const (
	attrGetUint32 = 7
	attrGetUint64 = 8
	attrGetGuid   = 10
	attrGetBlobSz = 14
	attrGetBlob   = 15
	attrSetGuid   = 24

	activateObject = 33

	sampleSetTime        = 36
	sampleGetBufferByIdx = 40
	sampleAddBuffer      = 42

	bufferLock             = 3
	bufferUnlock           = 4
	bufferSetCurrentLength = 6

	transformGetStreamIDs        = 5
	transformGetOutputTypeList   = 14
	transformSetInputType        = 15
	transformSetOutputType       = 16
	transformProcessMessage      = 23
	transformProcessInput        = 24
	transformProcessOutput       = 25
	transformGetOutputStreamInfo = 7

	codecAPISetValue = 9

	dxgiBufferGetResource    = 3
	dxgiBufferGetSubresource = 4

	textureGetDesc = 10

	contextMap          = 14
	contextUnmap        = 15
	contextCopyResource = 47
	contextClearRTV     = 50
	usageStaging        = 3
	cpuAccessRead       = 0x20000
	mapRead             = 1
	deviceCreateRTV     = 9

	videoDeviceCreateProcessor = 4
	videoDeviceCreateInView    = 8
	videoDeviceCreateOutView   = 9
	videoDeviceCreateEnum      = 10
	enumeratorCheckFormat      = 8

	videoCtxSetOutputTargetRect = 13
	videoCtxSetOutputColorSpace = 15
	videoCtxSetStreamColorSpace = 28
	videoCtxSetStreamSourceRect = 30
	videoCtxSetStreamDestRect   = 31
	videoCtxBlt                 = 53

	keyedMutexBusy = 0x102 // WAIT_TIMEOUT from IDXGIKeyedMutex::AcquireSync
)

const (
	// slotWaitSliceMillis is one AcquireSync wait for a shared surface slot.
	slotWaitSliceMillis = 20
	// slotWaitBudgetMillis is how long a picture or readback waits for the
	// renderer to let go of a slot before it is reported as busy. The renderer
	// holds a slot only while it submits one frame's draws, so a wait lasts at
	// most one present; giving up after a short slice instead would drop a
	// picture the decoder already consumed, leaving its rectangle showing an
	// older frame until something happened to repaint it whole.
	slotWaitBudgetMillis = 1000
)

const (
	mfMajorTypeVideo = 0x73646976 // 'vids' in little endian
	mfVideoH264      = 0x34363248 // 'H264'
	mfVideoNV12      = 0x3231564e // 'NV12'

	mftMessageSetD3DManager    = 0x00000002
	mftMessageBeginStreaming   = 0x10000000
	mftMessageStartOfStream    = 0x10000003
	mftOutputProvidesSamples   = 0x00000100
	mftOutputCanProvideSamples = 0x00000200
	mftOutputFormatChange      = 0x00000100

	mfErrorNotAccepting   = 0xC00D36B5
	mfErrorNoMoreTypes    = 0xC00D36B9
	mfErrorStreamChange   = 0xC00D6D61
	mfErrorNeedMoreInput  = 0xC00D6D72
	mfErrorUnsupportedD3D = 0xC00D6D76
	eNotImplemented       = 0x80004001

	mfVideoInterlaceMixed  = 7
	mfInterlaceProgressive = 0

	dxgiFormatNV12 = 103
	dxgiFormatBGRA = 87

	d3d11VpFormatInput  = 0x1
	d3d11VpFormatOutput = 0x2
)

var (
	iidStreamTransform      = syscall.GUID{Data1: 0xbf94c121, Data2: 0x5b05, Data3: 0x4e6f, Data4: [8]byte{0x80, 0x00, 0xba, 0x59, 0x89, 0x61, 0x41, 0x4d}}
	iidStreamCodecAPI       = syscall.GUID{Data1: 0x901db4c7, Data2: 0x31ce, Data3: 0x41a2, Data4: [8]byte{0x85, 0xdc, 0x8f, 0xa0, 0xbf, 0x41, 0xb8, 0xda}}
	iidStreamVideoDev       = syscall.GUID{Data1: 0x10ec4d5b, Data2: 0x975a, Data3: 0x4689, Data4: [8]byte{0xb9, 0xe4, 0xd0, 0xaa, 0xc3, 0x0f, 0xe3, 0x33}}
	iidStreamVideoCtx       = syscall.GUID{Data1: 0x61f21c45, Data2: 0x3c0e, Data3: 0x4a74, Data4: [8]byte{0x9c, 0xea, 0x67, 0x10, 0x0d, 0x9a, 0xd5, 0xe4}}
	iidStreamDxgiBuf        = syscall.GUID{Data1: 0xe7174cfa, Data2: 0x1c9e, Data3: 0x48b1, Data4: [8]byte{0x88, 0x66, 0x62, 0x62, 0x26, 0xbf, 0xc2, 0x58}}
	iidStreamTexture        = syscall.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidStreamD3DMultithread = syscall.GUID{Data1: 0x9b7e4e00, Data2: 0x342c, Data3: 0x4106, Data4: [8]byte{0xa1, 0x9f, 0x4f, 0x27, 0x04, 0xf6, 0x89, 0xf0}}

	mfCategoryVideoDecoder = syscall.GUID{Data1: 0xd6c02d4b, Data2: 0x6833, Data3: 0x45b4, Data4: [8]byte{0x97, 0x1a, 0x05, 0xa4, 0xb0, 0x4b, 0xab, 0x91}}
	mfMediaTypeVideo       = guidOf(mfMajorTypeVideo)
	mfVideoFormatH264      = guidOf(mfVideoH264)
	mfVideoFormatNV12      = guidOf(mfVideoNV12)
	mfMTMajorType          = syscall.GUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfMTSubtype            = syscall.GUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfMTFrameSize          = syscall.GUID{Data1: 0x1652c33d, Data2: 0xd6b2, Data3: 0x4012, Data4: [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	mfMTInterlaceMode      = syscall.GUID{Data1: 0xe2724bb8, Data2: 0xe676, Data3: 0x4806, Data4: [8]byte{0xb4, 0xb2, 0xa8, 0xd6, 0xef, 0xb4, 0x4c, 0xcd}}
	mfMTMinDisplayAperture = syscall.GUID{Data1: 0xd7388766, Data2: 0x18fe, Data3: 0x48c6, Data4: [8]byte{0xa1, 0x77, 0xee, 0x89, 0x48, 0x67, 0xc8, 0xc4}}
	mfMTGeometricAperture  = syscall.GUID{Data1: 0x66758743, Data2: 0x7e5f, Data3: 0x400d, Data4: [8]byte{0x98, 0x0a, 0xaa, 0x85, 0x96, 0xc8, 0x56, 0x96}}
	mfMTYuvMatrix          = syscall.GUID{Data1: 0x3e23d450, Data2: 0x2c75, Data3: 0x4d25, Data4: [8]byte{0xa0, 0x0e, 0xb9, 0x16, 0x70, 0xd1, 0x23, 0x27}}
	mfMTNominalRange       = syscall.GUID{Data1: 0xc21b8ee5, Data2: 0xb956, Data3: 0x4071, Data4: [8]byte{0x8d, 0xaf, 0x32, 0x5e, 0xdf, 0x5c, 0xab, 0x11}}
	mfTransformFlagsAttr   = syscall.GUID{Data1: 0x9359bb7e, Data2: 0x6275, Data3: 0x46c4, Data4: [8]byte{0xa0, 0x25, 0x1c, 0x01, 0xe4, 0x5f, 0x1a, 0x86}}
	mfLowLatency           = syscall.GUID{Data1: 0x9c27891a, Data2: 0xed7a, Data3: 0x40e1, Data4: [8]byte{0x88, 0xe8, 0xb2, 0x27, 0x27, 0xa0, 0x24, 0xee}}
)

func guidOf(code uint32) syscall.GUID {
	return syscall.GUID{Data1: code, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
}

type mftRegisterTypeInfo struct {
	MajorType syscall.GUID
	Subtype   syscall.GUID
}

type mftOutputStreamInfo struct {
	Flags     uint32
	Size      uint32
	Alignment uint32
}

type mftOutputDataBuffer struct {
	StreamID uint32
	Sample   uintptr
	Status   uint32
	Events   uintptr
}

type mfVariant struct {
	VT       uint16
	reserved [3]uint16
	Val      uint64
	_        uint64
}

type dxgiRational struct{ Numerator, Denominator uint32 }

type videoProcessorContentDesc struct {
	InputFrameFormat uint32
	InputFrameRate   dxgiRational
	InputWidth       uint32
	InputHeight      uint32
	OutputFrameRate  dxgiRational
	OutputWidth      uint32
	OutputHeight     uint32
	Usage            uint32
}

type videoProcessorStream struct {
	Enable                uint32
	OutputIndex           uint32
	InputFrameOrField     uint32
	PastFrames            uint32
	FutureFrames          uint32
	ppPastSurfaces        uintptr
	pInputSurface         uintptr
	ppFutureSurfaces      uintptr
	ppPastSurfacesRight   uintptr
	pInputSurfaceRight    uintptr
	ppFutureSurfacesRight uintptr
}

type rectI struct{ Left, Top, Right, Bottom int32 }

// StreamDecoder decodes an H.264 Annex B stream into one shared BGRA texture
// of the surface size given at creation.
type StreamDecoder struct {
	d *streamDecoder
}

// NewH264StreamDecoder opens a GPU H.264 decoder whose persistent surface is
// width by height pixels.
func NewH264StreamDecoder(width, height int) (*StreamDecoder, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("video: the decoder surface must have a positive size")
	}
	if err := loadMediaFoundation(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const coinitMultithreaded = 0
	initialized := false
	if hr, _, _ := mfAPI.initCOM.Call(0, coinitMultithreaded); hr == 0 || hr == 1 {
		initialized = true
	}
	if initialized {
		defer mfAPI.uninitCOM.Call()
	}
	s := &streamDecoder{surfaceW: width, surfaceH: height, curSlot: -1, waitKeyframe: true, pending: make(map[int64]streamPlacement)}
	if err := s.open(); err != nil {
		s.release()
		return nil, err
	}
	return &StreamDecoder{d: s}, nil
}

func streamError(op string, hr uintptr) error {
	return fmt.Errorf("video: %s: %#x", op, uint32(hr))
}

func (d *streamDecoder) open() error {
	var err error
	if d.device, d.context, err = newVideoDevice(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	if !hresultFailed(invoke(d.device, comQueryInterface, uintptr(unsafe.Pointer(&iidStreamD3DMultithread)), uintptr(unsafe.Pointer(&d.protected)))) {
		invoke(d.protected, multithreadSetProtected, 1)
	}
	if hr := invoke(d.device, comQueryInterface, uintptr(unsafe.Pointer(&iidStreamVideoDev)), uintptr(unsafe.Pointer(&d.videoDevice))); hresultFailed(hr) {
		return fmt.Errorf("%w: ID3D11VideoDevice: %#x", ErrUnsupported, uint32(hr))
	}
	if hr := invoke(d.context, comQueryInterface, uintptr(unsafe.Pointer(&iidStreamVideoCtx)), uintptr(unsafe.Pointer(&d.videoCtx))); hresultFailed(hr) {
		return fmt.Errorf("%w: ID3D11VideoContext: %#x", ErrUnsupported, uint32(hr))
	}
	var token uint32
	if hr, _, _ := mfAPI.deviceManager.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&d.manager))); hresultFailed(hr) {
		return fmt.Errorf("video: MFCreateDXGIDeviceManager: %#x", uint32(hr))
	}
	if hr := invoke(d.manager, managerReset, d.device, uintptr(token)); hresultFailed(hr) {
		return fmt.Errorf("video: IMFDXGIDeviceManager.ResetDevice: %#x", uint32(hr))
	}
	transform, inputID, outputID, err := d.openTransform()
	if err != nil {
		return err
	}
	d.transform, d.inputID, d.outputID = transform, inputID, outputID
	return nil
}

// openTransform enumerates synchronous H.264 decoder MFTs and configures the
// first that accepts Direct3D 11 output through d.manager.
func (d *streamDecoder) openTransform() (uintptr, uint32, uint32, error) {
	in := mftRegisterTypeInfo{MajorType: mfMediaTypeVideo, Subtype: mfVideoFormatH264}
	flags := uint32(0x1 | 0x2 | 0x4 | 0x10 | 0x40) // SYNCMFT|ASYNCMFT|HARDWARE|LOCALMFT|SORTANDFILTER
	var activates *uintptr
	var count uint32
	hr := mftEnumEx(mfCategoryVideoDecoder, flags, &in, nil, &activates, &count)
	if hresultFailed(hr) {
		return 0, 0, 0, fmt.Errorf("%w: MFTEnumEx: %#x", ErrUnsupported, uint32(hr))
	}
	if activates == nil || count == 0 {
		return 0, 0, 0, fmt.Errorf("%w: no H.264 decoder MFT", ErrUnsupported)
	}
	defer mfAPI.freeMemory.Call(uintptr(unsafe.Pointer(activates)))
	list := unsafe.Slice(activates, count)
	var lastErr error
	for _, activate := range list {
		if activate == 0 {
			continue
		}
		var f uint32
		if hresultFailed(invoke(activate, attrGetUint32, uintptr(unsafe.Pointer(&mfTransformFlagsAttr)), uintptr(unsafe.Pointer(&f)))) {
			f = 0
		}
		if f != 0 && (f&0x1 == 0 || f&0x4 != 0) {
			continue
		}
		var transform uintptr
		if hr := invoke(activate, activateObject, uintptr(unsafe.Pointer(&iidStreamTransform)), uintptr(unsafe.Pointer(&transform))); hresultFailed(hr) || transform == 0 {
			continue
		}
		t, inID, outID, err := d.configureTransform(transform)
		if err != nil {
			releaseCom(&transform)
			lastErr = err
			continue
		}
		return t, inID, outID, nil
	}
	if lastErr != nil {
		return 0, 0, 0, lastErr
	}
	return 0, 0, 0, fmt.Errorf("%w: no synchronous H.264 decoder MFT", ErrUnsupported)
}

func (d *streamDecoder) configureTransform(transform uintptr) (uintptr, uint32, uint32, error) {
	if hr := invoke(transform, transformProcessMessage, mftMessageSetD3DManager, d.manager); hresultFailed(hr) {
		return 0, 0, 0, fmt.Errorf("video: cannot attach the Direct3D device to the H.264 decoder: %#x", uint32(hr))
	}
	var codecAPI uintptr
	if !hresultFailed(invoke(transform, comQueryInterface, uintptr(unsafe.Pointer(&iidStreamCodecAPI)), uintptr(unsafe.Pointer(&codecAPI)))) && codecAPI != 0 {
		v := mfVariant{VT: 19, Val: 1} // VT_UI4
		invoke(codecAPI, codecAPISetValue, uintptr(unsafe.Pointer(&mfLowLatency)), uintptr(unsafe.Pointer(&v)))
		releaseCom(&codecAPI)
	}
	var inputID, outputID uint32
	hr := invoke(transform, transformGetStreamIDs, 1, uintptr(unsafe.Pointer(&inputID)), 1, uintptr(unsafe.Pointer(&outputID)))
	if hr == eNotImplemented {
		inputID, outputID = 0, 0
	} else if hresultFailed(hr) {
		return 0, 0, 0, streamError("IMFTransform.GetStreamIDs", hr)
	}
	var mt uintptr
	if hr, _, _ := mfAPI.mediaType.Call(uintptr(unsafe.Pointer(&mt))); hresultFailed(hr) || mt == 0 {
		return 0, 0, 0, streamError("MFCreateMediaType", hr)
	}
	invoke(mt, attrSetGuid, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeVideo)))
	invoke(mt, attrSetGuid, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&mfVideoFormatH264)))
	invoke(mt, attrSetUint32, uintptr(unsafe.Pointer(&mfMTInterlaceMode)), uintptr(mfVideoInterlaceMixed))
	hr = invoke(transform, transformSetInputType, uintptr(inputID), mt, 0)
	releaseCom(&mt)
	if hresultFailed(hr) {
		if uint32(hr) == mfErrorUnsupportedD3D {
			return 0, 0, 0, fmt.Errorf("%w: the H.264 decoder does not accept Direct3D output: %#x", ErrUnsupported, uint32(hr))
		}
		return 0, 0, 0, streamError("IMFTransform.SetInputType", hr)
	}
	if err := d.negotiateOutputType(transform, outputID); err != nil {
		return 0, 0, 0, err
	}
	if hr := invoke(transform, transformProcessMessage, mftMessageBeginStreaming, 0); hresultFailed(hr) && uint32(hr) != uint32(eNotImplemented) {
		return 0, 0, 0, streamError("IMFTransform.ProcessMessage(BEGIN_STREAMING)", hr)
	}
	d.streaming = true
	d.needStart = true
	return transform, inputID, outputID, nil
}

func (d *streamDecoder) negotiateOutputType(transform uintptr, outputID uint32) error {
	var chosen uintptr
	for i := uint32(0); i < 64; i++ {
		var mt uintptr
		hr := invoke(transform, transformGetOutputTypeList, uintptr(outputID), uintptr(i), uintptr(unsafe.Pointer(&mt)))
		if hr == mfErrorNoMoreTypes {
			break
		}
		if hresultFailed(hr) {
			return streamError("IMFTransform.GetOutputAvailableType", hr)
		}
		var sub syscall.GUID
		if hresultFailed(invoke(mt, attrGetGuid, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&sub)))) || sub != mfVideoFormatNV12 {
			releaseCom(&mt)
			continue
		}
		if hr := invoke(transform, transformSetOutputType, uintptr(outputID), mt, 0); hresultFailed(hr) {
			releaseCom(&mt)
			return streamError("IMFTransform.SetOutputType", hr)
		}
		chosen = mt
		break
	}
	if chosen == 0 {
		return fmt.Errorf("%w: the H.264 decoder offers no NV12 output on this device", ErrUnsupported)
	}
	d.readOutputGeometry(chosen)
	releaseCom(&chosen)
	var info mftOutputStreamInfo
	if hr := invoke(transform, transformGetOutputStreamInfo, uintptr(outputID), uintptr(unsafe.Pointer(&info))); hresultFailed(hr) {
		return streamError("IMFTransform.GetOutputStreamInfo", hr)
	}
	d.providesSamples = info.Flags&(mftOutputProvidesSamples|mftOutputCanProvideSamples) != 0
	d.releaseProcessor()
	return nil
}

func (d *streamDecoder) readOutputGeometry(mt uintptr) {
	w, h := d.codedW, d.codedH
	var packed uint64
	if !hresultFailed(invoke(mt, attrGetUint64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(unsafe.Pointer(&packed)))) {
		w, h = int(packed>>32), int(uint32(packed))
	}
	if w <= 0 || h <= 0 {
		// Some decoders report the frame size only after the stream change.
		return
	}
	display := streamRect{Width: w, Height: h}
	for _, key := range []*syscall.GUID{&mfMTMinDisplayAperture, &mfMTGeometricAperture} {
		var size uint32
		if hresultFailed(invoke(mt, attrGetBlobSz, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&size)))) || size < 16 || size > 64 {
			continue
		}
		var buf [64]byte
		if hresultFailed(invoke(mt, attrGetBlob, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&buf[0])), uintptr(size), 0)) {
			continue
		}
		x := int(int16(uint16(buf[2]) | uint16(buf[3])<<8))
		y := int(int16(uint16(buf[6]) | uint16(buf[7])<<8))
		aw := int(int32(uint32(buf[8]) | uint32(buf[9])<<8 | uint32(buf[10])<<16 | uint32(buf[11])<<24))
		ah := int(int32(uint32(buf[12]) | uint32(buf[13])<<8 | uint32(buf[14])<<16 | uint32(buf[15])<<24))
		if aw > 0 && ah > 0 && x >= 0 && y >= 0 && x+aw <= w && y+ah <= h {
			display = streamRect{X: x, Y: y, Width: aw, Height: ah}
			break
		}
	}
	d.codedW, d.codedH, d.display = w, h, display
}

// sharedTextureFailed records that the renderer could not open a surface
// texture, so Decode reports the failure instead of painting black.
func (d *streamDecoder) sharedTextureFailed(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.failure != nil {
		return
	}
	d.failure = fmt.Errorf("video: renderer could not open shared texture: %w", err)
}

// Decode feeds one Annex B H.264 access unit and draws the picture it produces
// into dest of the surface texture.
func (d *StreamDecoder) Decode(accessUnit []byte, dest Rect, mask ...Rect) (StreamPicture, bool, error) {
	if d == nil || d.d == nil {
		return StreamPicture{}, false, ErrUnsupported
	}
	return d.d.Decode(accessUnit, dest, mask)
}

// ReadPixels copies rect of the current surface into dst as tightly packed
// BGRA rows. It synchronizes with the GPU and is meant for occasional reads
// rather than every frame.
func (d *StreamDecoder) ReadPixels(dst []byte, rect Rect) error {
	if d == nil || d.d == nil {
		return ErrUnsupported
	}
	return d.d.ReadPixels(dst, rect)
}

// Close releases the decoder and its surface textures.
func (d *StreamDecoder) Close() error {
	if d != nil && d.d != nil {
		d.d.Close()
	}
	return nil
}

func (d *streamDecoder) Decode(accessUnit []byte, destRect Rect, mask []Rect) (StreamPicture, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return StreamPicture{}, false, nil
	}
	if d.failure != nil {
		return StreamPicture{}, false, d.failure
	}
	dest := streamRect{X: destRect.X, Y: destRect.Y, Width: destRect.Width, Height: destRect.Height}
	if dest.empty() || len(accessUnit) == 0 {
		return StreamPicture{}, false, nil
	}
	data, send := d.prepareInput(accessUnit)
	if !send {
		return StreamPicture{}, false, nil
	}
	if d.needStart {
		hr := invoke(d.transform, transformProcessMessage, mftMessageStartOfStream, 0)
		if hresultFailed(hr) && uint32(hr) != uint32(eNotImplemented) {
			return StreamPicture{}, false, streamError("IMFTransform.ProcessMessage(START_OF_STREAM)", hr)
		}
		d.needStart = false
	}
	d.sampleTime += 333333 // 30 fps in 100 ns units; only orders the decoder's samples
	ts := d.sampleTime
	sample, err := d.newInputSample(data, ts)
	if err != nil {
		return StreamPicture{}, false, err
	}
	defer releaseCom(&sample)
	accepted := false
	drew := false
	var updated streamRect
	d.regions = d.regions[:0]
	placement := streamPlacement{dest: dest, mask: mask}
	for attempt := 0; attempt < 2; attempt++ {
		hr := invoke(d.transform, transformProcessInput, uintptr(d.inputID), sample, 0)
		if hr == mfErrorNotAccepting && attempt == 0 {
			// Drain the picture the transform is holding before retrying the unit.
			if err := d.drainOutputs(placement, &drew, &updated); err != nil {
				return StreamPicture{}, false, err
			}
			continue
		}
		if hresultFailed(hr) {
			return StreamPicture{}, false, streamError("IMFTransform.ProcessInput", hr)
		}
		accepted = true
		break
	}
	if !accepted {
		return StreamPicture{}, false, streamError("IMFTransform.ProcessInput", mfErrorNotAccepting)
	}
	d.pending[ts] = placement
	d.prefix = d.prefix[:0]
	if err := d.drainOutputs(placement, &drew, &updated); err != nil {
		delete(d.pending, ts)
		return StreamPicture{}, false, err
	}
	// Only delayed samples need an owned copy of the caller's mask.
	if _, pending := d.pending[ts]; pending && len(mask) > 0 {
		placement.mask = slices.Clone(mask)
		d.pending[ts] = placement
	}
	if !drew {
		return StreamPicture{}, false, nil
	}
	slot := &d.slots[d.curSlot]
	if slot.handle == 0 || slot.id == 0 {
		return StreamPicture{}, false, errors.New("video: no surface texture after decode")
	}
	return StreamPicture{
		Picture: Picture{Handle: slot.handle, ID: slot.id, W: d.surfaceW, H: d.surfaceH},
		Updated: Rect(updated),
		Regions: d.regions,
	}, true, nil
}

type streamMapped struct {
	Data       unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

// ReadPixels copies rect of the current shared texture back to dst as tightly
// packed BGRA rows.
func (d *streamDecoder) ReadPixels(dst []byte, rect Rect) error {
	if rect.X < 0 || rect.Y < 0 || rect.Width <= 0 || rect.Height <= 0 {
		return errors.New("video: the readback rectangle is empty")
	}
	rowBytes := rect.Width * 4
	if len(dst) < rowBytes*rect.Height {
		return errors.New("video: the readback buffer is too small")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("video: the decoder is closed")
	}
	if rect.X+rect.Width > d.surfaceW || rect.Y+rect.Height > d.surfaceH {
		return errors.New("video: the readback rectangle is outside the surface")
	}
	if d.curSlot < 0 || d.slots[d.curSlot].tex == 0 {
		return errors.New("video: no picture to read back")
	}
	if d.staging == 0 {
		const formatBGRA = 87
		desc := texture2DDesc{
			Width: uint32(d.surfaceW), Height: uint32(d.surfaceH), MipLevels: 1, ArraySize: 1,
			Format: formatBGRA, SampleCount: 1, Usage: usageStaging, CPUAccessFlags: cpuAccessRead,
		}
		if hr := invoke(d.device, deviceCreateTexture, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.staging))); hresultFailed(hr) || d.staging == 0 {
			d.staging = 0
			return streamError("ID3D11Device.CreateTexture2D(readback)", hr)
		}
	}
	slot := &d.slots[d.curSlot]
	if hr := d.acquireSlot(slot); hresultFailed(hr) {
		return streamError("IDXGIKeyedMutex.AcquireSync", hr)
	} else if hr == keyedMutexBusy {
		return errors.New("video: the shared surface is busy")
	}
	invoke(d.context, contextCopyResource, d.staging, slot.tex)
	invoke(slot.mutex, keyedMutexRelease, 0)
	var mapped streamMapped
	if hr := invoke(d.context, contextMap, d.staging, 0, mapRead, 0, uintptr(unsafe.Pointer(&mapped))); hresultFailed(hr) || mapped.Data == nil {
		return streamError("ID3D11DeviceContext.Map", hr)
	}
	defer invoke(d.context, contextUnmap, d.staging, 0)
	pitch := int(mapped.RowPitch)
	if pitch < d.surfaceW*4 {
		return fmt.Errorf("video: readback row pitch %d is narrower than %d pixels", pitch, d.surfaceW)
	}
	source := unsafe.Slice((*byte)(mapped.Data), pitch*(d.surfaceH-1)+d.surfaceW*4)
	for y := 0; y < rect.Height; y++ {
		srcOff := (rect.Y+y)*pitch + rect.X*4
		dstOff := y * rowBytes
		copy(dst[dstOff:dstOff+rowBytes], source[srcOff:srcOff+rowBytes])
	}
	return nil
}

// prepareInput filters parameter sets and key-frame waits, returning the
// access unit to send and whether a picture should be sent at all.
func (d *streamDecoder) prepareInput(data []byte) ([]byte, bool) {
	hasVCL, hasKey, hasSPS, hasPPS := false, false, false, false
	nals := scanAnnexB(data)
	for _, nal := range nals {
		// NAL payload starts after a 3- or 4-byte start code.
		off := 3
		if len(nal) >= 4 && nal[2] == 0 && nal[3] == 1 {
			off = 4
		} else if len(nal) < 3 || nal[2] != 1 {
			continue
		}
		if off >= len(nal) {
			continue
		}
		typ := nal[off] & 0x1f
		switch typ {
		case 7:
			hasSPS = true
			d.sps = append(d.sps[:0], nal...)
		case 8:
			hasPPS = true
			d.pps = append(d.pps[:0], nal...)
		case 5:
			hasVCL, hasKey = true, true
		case 1, 2, 3, 4:
			hasVCL = true
		}
	}
	if !hasVCL {
		if len(d.prefix)+len(data) <= 1<<20 {
			d.prefix = append(d.prefix, data...)
		}
		return nil, false
	}
	if d.waitKeyframe {
		if !hasKey {
			return nil, false
		}
		d.waitKeyframe = false
	}
	headLen := len(d.prefix)
	if hasKey && !hasSPS {
		headLen += len(d.sps)
	}
	if hasKey && !hasPPS {
		headLen += len(d.pps)
	}
	if headLen == 0 {
		return data, true
	}
	d.annex = append(d.annex[:0], d.prefix...)
	if hasKey && !hasSPS {
		d.annex = append(d.annex, d.sps...)
	}
	if hasKey && !hasPPS {
		d.annex = append(d.annex, d.pps...)
	}
	d.annex = append(d.annex, data...)
	return d.annex, true
}

// scanAnnexB returns the NAL units of data with their start codes.
func scanAnnexB(data []byte) [][]byte {
	var out [][]byte
	start := -1
	for i := 0; i+2 < len(data); {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			if start >= 0 {
				out = append(out, data[start:i])
			}
			start = i
			i += 3
			continue
		}
		if i+3 < len(data) && data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 {
			if start >= 0 {
				out = append(out, data[start:i])
			}
			start = i
			i += 4
			continue
		}
		i++
	}
	if start >= 0 {
		out = append(out, data[start:])
	}
	return out
}

func (d *streamDecoder) newInputSample(data []byte, ts int64) (uintptr, error) {
	var buf uintptr
	if hr, _, _ := mfAPI.memoryBuffer.Call(uintptr(len(data)), uintptr(unsafe.Pointer(&buf))); hresultFailed(hr) || buf == 0 {
		return 0, streamError("MFCreateMemoryBuffer", hr)
	}
	defer releaseCom(&buf)
	var ptr *byte
	var maxLen, curLen uint32
	if hr := invoke(buf, bufferLock, uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&curLen))); hresultFailed(hr) || ptr == nil || int(maxLen) < len(data) {
		return 0, streamError("IMFMediaBuffer.Lock", hr)
	}
	copy(unsafe.Slice(ptr, len(data)), data)
	invoke(buf, bufferUnlock)
	if hr := invoke(buf, bufferSetCurrentLength, uintptr(len(data))); hresultFailed(hr) {
		return 0, streamError("IMFMediaBuffer.SetCurrentLength", hr)
	}
	var sample uintptr
	if hr, _, _ := mfAPI.sample.Call(uintptr(unsafe.Pointer(&sample))); hresultFailed(hr) || sample == 0 {
		return 0, streamError("MFCreateSample", hr)
	}
	if hr := invoke(sample, sampleAddBuffer, buf); hresultFailed(hr) {
		releaseCom(&sample)
		return 0, streamError("IMFSample.AddBuffer", hr)
	}
	invoke(sample, sampleSetTime, uintptr(ts))
	return sample, nil
}

func (d *streamDecoder) drainOutputs(currentDest streamPlacement, drew *bool, updated *streamRect) error {
	for changes := 0; changes < 4; {
		if !d.providesSamples {
			// The transform wants caller-provided output storage. Only DXGI
			// samples can stay on the GPU, so a decoder that does not provide
			// them cannot use this path.
			return fmt.Errorf("%w: the H.264 decoder does not provide Direct3D output samples", ErrUnsupported)
		}
		out := mftOutputDataBuffer{StreamID: d.outputID}
		var status uint32
		hr := invoke(d.transform, transformProcessOutput, 0, 1, uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&status)))
		if out.Events != 0 {
			releaseCom(&out.Events)
		}
		switch {
		case hr == mfErrorStreamChange || (hr == 0 && out.Sample == 0 && status&mftOutputFormatChange != 0):
			if out.Sample != 0 {
				releaseCom(&out.Sample)
			}
			changes++
			if err := d.negotiateOutputType(d.transform, d.outputID); err != nil {
				return err
			}
			continue
		case hr == mfErrorNeedMoreInput:
			if out.Sample != 0 {
				releaseCom(&out.Sample)
			}
			return nil
		case hresultFailed(hr):
			if out.Sample != 0 {
				releaseCom(&out.Sample)
			}
			return streamError("IMFTransform.ProcessOutput", hr)
		case out.Sample == 0:
			continue
		}
		sample := out.Sample
		dest := currentDest
		var ts int64
		if !hresultFailed(invoke(sample, 35, uintptr(unsafe.Pointer(&ts)))) {
			if p, ok := d.pending[ts]; ok {
				dest = p
				delete(d.pending, ts)
			}
		}
		if len(d.pending) > 32 {
			clear(d.pending)
		}
		drawn, ok, err := d.presentSample(sample, dest)
		releaseCom(&sample)
		if err != nil {
			return err
		}
		if ok {
			*drew = true
			*updated = unionStreamRect(*updated, drawn)
		}
	}
	return nil
}

// acquireSlot waits until the renderer releases slot's keyed mutex and acquires
// it for the decoder. A renderer holds a shared texture only while it submits
// one frame's draws, so the wait is bounded by one present; the whole wait is
// spent before giving up rather than dropping a picture on the first busy
// slice. It returns the granted key's status, or keyedMutexBusy when the
// renderer kept the slot for the whole budget, or a real failure status.
func (d *streamDecoder) acquireSlot(slot *frameSlot) uintptr {
	for waited := 0; waited < slotWaitBudgetMillis; waited += slotWaitSliceMillis {
		if d.closing.Load() {
			return eNotImplemented
		}
		hr := invoke(slot.mutex, keyedMutexAcquire, 0, slotWaitSliceMillis)
		if hr == keyedMutexBusy {
			continue
		}
		return hr
	}
	return keyedMutexBusy
}

// presentSample converts the NV12 texture of sample into the persistent BGRA
// surface texture and returns whether a new picture was drawn.
func (d *streamDecoder) presentSample(sample uintptr, placement streamPlacement) (streamRect, bool, error) {
	dest := placement.dest
	var buf uintptr
	if hr := invoke(sample, sampleGetBufferByIdx, 0, uintptr(unsafe.Pointer(&buf))); hresultFailed(hr) || buf == 0 {
		return streamRect{}, false, streamError("IMFSample.GetBufferByIndex", hr)
	}
	defer releaseCom(&buf)
	var dxgi uintptr
	if hr := invoke(buf, comQueryInterface, uintptr(unsafe.Pointer(&iidStreamDxgiBuf)), uintptr(unsafe.Pointer(&dxgi))); hresultFailed(hr) || dxgi == 0 {
		return streamRect{}, false, fmt.Errorf("%w: the H.264 decoder returned a system-memory buffer", ErrUnsupported)
	}
	defer releaseCom(&dxgi)
	var tex uintptr
	if hr := invoke(dxgi, dxgiBufferGetResource, uintptr(unsafe.Pointer(&iidStreamTexture)), uintptr(unsafe.Pointer(&tex))); hresultFailed(hr) || tex == 0 {
		return streamRect{}, false, streamError("IMFDXGIBuffer.GetResource", hr)
	}
	defer releaseCom(&tex)
	var subresource uint32
	invoke(dxgi, dxgiBufferGetSubresource, uintptr(unsafe.Pointer(&subresource)))
	var desc texture2DDesc
	invoke(tex, textureGetDesc, uintptr(unsafe.Pointer(&desc)))
	if desc.Format != dxgiFormatNV12 {
		return streamRect{}, false, fmt.Errorf("%w: the H.264 decoder returned texture format %d, need NV12", ErrUnsupported, desc.Format)
	}
	if d.display.empty() {
		if d.codedW <= 0 || d.codedH <= 0 {
			d.codedW, d.codedH = int(desc.Width), int(desc.Height)
			d.display = streamRect{Width: int(desc.Width), Height: int(desc.Height)}
		} else {
			d.display = streamRect{Width: d.codedW, Height: d.codedH}
		}
	}
	if err := d.ensureProcessor(int(desc.Width), int(desc.Height)); err != nil {
		return streamRect{}, false, err
	}
	if !d.slotOK {
		if err := d.ensureSlots(); err != nil {
			return streamRect{}, false, err
		}
	}
	// When the decoded picture reaches dest's far edge it is addressed in
	// surface coordinates (a surface-wide picture, often with only a dirty
	// rectangle named); otherwise it is local to dest and sits at its corner.
	placeX, placeY := 0, 0
	if d.display.Width < dest.X+dest.Width || d.display.Height < dest.Y+dest.Height {
		placeX, placeY = dest.X, dest.Y
	}
	x1 := max(dest.X, 0, placeX)
	y1 := max(dest.Y, 0, placeY)
	x2 := min(dest.X+dest.Width, d.surfaceW, placeX+d.display.Width)
	y2 := min(dest.Y+dest.Height, d.surfaceH, placeY+d.display.Height)
	if x2 <= x1 || y2 <= y1 {
		return streamRect{}, false, nil
	}
	srcX := d.display.X + (x1 - placeX)
	srcY := d.display.Y + (y1 - placeY)
	srcW := x2 - x1
	srcH := y2 - y1
	if srcX < 0 || srcY < 0 || srcX+srcW > int(desc.Width) || srcY+srcH > int(desc.Height) {
		return streamRect{}, false, nil
	}

	start := len(d.regions)
	d.regions = appendStreamRegions(d.regions, Rect{X: x1, Y: y1, Width: srcW, Height: srcH}, placement.mask)
	regions := d.regions[start:]
	if len(regions) == 0 {
		return streamRect{}, false, nil
	}

	target := 0
	if d.curSlot >= 0 {
		target = 1 - d.curSlot
	}
	slot := &d.slots[target]
	if hr := d.acquireSlot(slot); hresultFailed(hr) {
		return streamRect{}, false, streamError("IDXGIKeyedMutex.AcquireSync", hr)
	} else if hr == keyedMutexBusy {
		// The picture is already decoded and consumed; reporting the busy slot
		// as an error lets the caller restart the stream instead of dropping
		// this frame's update without a trace.
		return streamRect{}, false, errors.New("video: the shared surface stayed busy")
	}
	// A partial picture keeps the rest of the surface: copy the other slot
	// into this one before drawing into it.
	if d.curSlot >= 0 && !(len(regions) == 1 && regions[0] == (Rect{Width: d.surfaceW, Height: d.surfaceH})) {
		invoke(d.context, contextCopyResource, slot.tex, d.slots[d.curSlot].tex)
	}
	var inView uintptr
	inDesc := struct {
		FourCC        uint32
		ViewDimension uint32
		MipSlice      uint32
		ArraySlice    uint32
	}{ViewDimension: 1, ArraySlice: subresource}
	if hr := invoke(d.videoDevice, videoDeviceCreateInView, tex, d.enumerator, uintptr(unsafe.Pointer(&inDesc)), uintptr(unsafe.Pointer(&inView))); hresultFailed(hr) || inView == 0 {
		invoke(slot.mutex, keyedMutexRelease, 0)
		return streamRect{}, false, streamError("ID3D11VideoDevice.CreateVideoProcessorInputView", hr)
	}
	outView := d.outViews[target]
	src := rectI{Left: int32(srcX), Top: int32(srcY), Right: int32(srcX + srcW), Bottom: int32(srcY + srcH)}
	dst := rectI{Left: int32(x1), Top: int32(y1), Right: int32(x2), Bottom: int32(y2)}

	invoke(d.videoCtx, videoCtxSetStreamSourceRect, d.processor, 0, 1, uintptr(unsafe.Pointer(&src)))
	invoke(d.videoCtx, videoCtxSetStreamDestRect, d.processor, 0, 1, uintptr(unsafe.Pointer(&dst)))
	var stream videoProcessorStream
	stream.Enable = 1
	stream.pInputSurface = inView
	// Keep the source and destination aligned, even for odd mask edges on
	// subsampled NV12. Clip the output, with one slot acquisition per sample.
	var bounds streamRect
	var hr uintptr
	for _, r := range regions {
		clip := rectI{Left: int32(r.X), Top: int32(r.Y), Right: int32(r.X + r.Width), Bottom: int32(r.Y + r.Height)}
		invoke(d.videoCtx, videoCtxSetOutputTargetRect, d.processor, 1, uintptr(unsafe.Pointer(&clip)))
		hr = invoke(d.videoCtx, videoCtxBlt, d.processor, outView, 0, 1, uintptr(unsafe.Pointer(&stream)))
		if hresultFailed(hr) {
			break
		}
		bounds = unionStreamRect(bounds, streamRect(r))
	}
	releaseCom(&inView)
	invoke(slot.mutex, keyedMutexRelease, 0)
	if hresultFailed(hr) {
		return streamRect{}, false, streamError("ID3D11VideoContext.VideoProcessorBlt", hr)
	}
	d.curSlot = target
	d.version++
	if d.version == 0 {
		d.version = 1
	}
	return bounds, true, nil
}

func (d *streamDecoder) ensureProcessor(inputW, inputH int) error {
	// Keep the output view bound to the processor's enumerator; rebuild if the
	// input geometry changed.
	if d.processor != 0 && d.procInputW == inputW && d.procInputH == inputH {
		return nil
	}
	d.releaseProcessor()
	content := videoProcessorContentDesc{
		InputFrameFormat: 0, // progressive
		InputFrameRate:   dxgiRational{30, 1},
		InputWidth:       uint32(inputW), InputHeight: uint32(inputH),
		OutputFrameRate: dxgiRational{30, 1},
		OutputWidth:     uint32(d.surfaceW), OutputHeight: uint32(d.surfaceH),
		Usage: 0, // playback normal
	}
	if hr := invoke(d.videoDevice, videoDeviceCreateEnum, uintptr(unsafe.Pointer(&content)), uintptr(unsafe.Pointer(&d.enumerator))); hresultFailed(hr) || d.enumerator == 0 {
		return fmt.Errorf("%w: CreateVideoProcessorEnumerator: %#x", ErrUnsupported, uint32(hr))
	}
	var inFlags, outFlags uint32
	if hr := invoke(d.enumerator, enumeratorCheckFormat, uintptr(dxgiFormatNV12), uintptr(unsafe.Pointer(&inFlags))); hresultFailed(hr) || inFlags&d3d11VpFormatInput == 0 {
		return fmt.Errorf("%w: the video processor cannot read NV12", ErrUnsupported)
	}
	if hr := invoke(d.enumerator, enumeratorCheckFormat, uintptr(dxgiFormatBGRA), uintptr(unsafe.Pointer(&outFlags))); hresultFailed(hr) || outFlags&d3d11VpFormatOutput == 0 {
		return fmt.Errorf("%w: the video processor cannot write BGRA", ErrUnsupported)
	}
	if hr := invoke(d.videoDevice, videoDeviceCreateProcessor, d.enumerator, 0, uintptr(unsafe.Pointer(&d.processor))); hresultFailed(hr) || d.processor == 0 {
		return fmt.Errorf("%w: CreateVideoProcessor: %#x", ErrUnsupported, uint32(hr))
	}
	// BT.709 for HD pictures, BT.601 below; limited range input, full range output.
	matrix := uint32(0)
	if d.codedW > 704 || d.codedH > 576 {
		matrix = 1
	}
	inputCS := uint32(1<<4) | (matrix << 2) // 16-235, YCbCr matrix
	outputCS := uint32(2 << 4)              // RGB full range 0-255
	invoke(d.videoCtx, videoCtxSetStreamColorSpace, d.processor, 0, uintptr(unsafe.Pointer(&inputCS)))
	invoke(d.videoCtx, videoCtxSetOutputColorSpace, d.processor, uintptr(unsafe.Pointer(&outputCS)))
	if d.slotOK {
		for i := range d.slots {
			var desc struct {
				ViewDimension uint32
				MipSlice      uint32
				FirstSlice    uint32
				ArraySize     uint32
			}
			desc.ViewDimension = 1
			if hr := invoke(d.videoDevice, videoDeviceCreateOutView, d.slots[i].tex, d.enumerator, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&d.outViews[i]))); hresultFailed(hr) || d.outViews[i] == 0 {
				return fmt.Errorf("%w: CreateVideoProcessorOutputView: %#x", ErrUnsupported, uint32(hr))
			}
		}
	}
	d.procInputW, d.procInputH = inputW, inputH
	return nil
}

func (d *streamDecoder) ensureSlots() error {
	for i := range d.slots {
		if !makeSharedSlot(d.device, d, &d.slots[i], d.surfaceW, d.surfaceH) {
			for j := 0; j < i; j++ {
				freeSharedSlot(&d.slots[j])
			}
			return errors.New("video: cannot create a shared surface texture")
		}
	}
	// Start both slots opaque black so a partial first picture keeps a black
	// surface outside its rectangle.
	black := [4]float32{0, 0, 0, 1}
	for i := range d.slots {
		var rtv uintptr
		if hr := invoke(d.device, deviceCreateRTV, d.slots[i].tex, 0, uintptr(unsafe.Pointer(&rtv))); hresultFailed(hr) || rtv == 0 {
			for j := range d.slots {
				freeSharedSlot(&d.slots[j])
			}
			return streamError("ID3D11Device.CreateRenderTargetView(surface)", hr)
		}
		if hr := d.acquireSlot(&d.slots[i]); hresultFailed(hr) || hr == keyedMutexBusy {
			releaseCom(&rtv)
			for j := range d.slots {
				freeSharedSlot(&d.slots[j])
			}
			return errors.New("video: cannot lock a new surface texture")
		}
		invoke(d.context, contextClearRTV, rtv, uintptr(unsafe.Pointer(&black[0])))
		invoke(d.slots[i].mutex, keyedMutexRelease, 0)
		releaseCom(&rtv)
	}
	if d.processor != 0 {
		for i := range d.slots {
			var desc struct {
				ViewDimension uint32
				MipSlice      uint32
				FirstSlice    uint32
				ArraySize     uint32
			}
			desc.ViewDimension = 1
			if hr := invoke(d.videoDevice, videoDeviceCreateOutView, d.slots[i].tex, d.enumerator, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&d.outViews[i]))); hresultFailed(hr) || d.outViews[i] == 0 {
				for j := range d.slots {
					freeSharedSlot(&d.slots[j])
				}
				return fmt.Errorf("%w: CreateVideoProcessorOutputView: %#x", ErrUnsupported, uint32(hr))
			}
		}
	}
	d.slotOK = true
	return nil
}

func (d *streamDecoder) releaseProcessor() {
	for i := range d.outViews {
		releaseCom(&d.outViews[i])
	}
	releaseCom(&d.processor)
	releaseCom(&d.enumerator)
	d.procInputW, d.procInputH = 0, 0
}

func (d *streamDecoder) Close() {
	if d == nil {
		return
	}
	// Let a Decode waiting for a renderer frame leave its wait, so closing
	// does not have to wait out the whole slot budget.
	d.closing.Store(true)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.closed = true
	d.release()
}

func (d *streamDecoder) release() {
	releaseCom(&d.staging)
	d.releaseProcessor()
	for i := range d.slots {
		freeSharedSlot(&d.slots[i])
	}
	releaseCom(&d.transform)
	releaseCom(&d.manager)
	releaseCom(&d.protected)
	releaseCom(&d.videoCtx)
	releaseCom(&d.videoDevice)
	releaseCom(&d.context)
	releaseCom(&d.device)
}
