//go:build !viva_host && linux && (amd64 || arm64)

package media

// GStreamer is optional and loaded on first use, like the other Linux system
// libraries. An appsink delivers bounded BGRA pictures, independent of the
// window system and renderer. No application-owned GLib main loop or polling
// timer is needed: streaming callbacks deliver frames and the bus delivers state.

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	gstNull         = 1
	gstPaused       = 3
	gstPlaying      = 4
	gstTime         = 3
	gstSeekFlush    = 1
	gstSeekAccurate = 2
	gstSeekSet      = 1
	gstSeekNone     = 0
)

var gstCoreErrorQuark, gstStreamErrorQuark func() uint32
var gstVideoMetaForBuffer func(unsafe.Pointer) *gstVideoMeta

var gst struct {
	once           sync.Once
	err            error
	init           func(unsafe.Pointer, unsafe.Pointer, **gstError) int32
	factory        func(string, string) unsafe.Pointer
	refSink        func(unsafe.Pointer) unsafe.Pointer
	unref          func(unsafe.Pointer)
	miniUnref      func(unsafe.Pointer)
	setState       func(unsafe.Pointer, int32) int32
	bus            func(unsafe.Pointer) unsafe.Pointer
	busHandler     func(unsafe.Pointer, uintptr, uintptr, uintptr)
	parseError     func(unsafe.Pointer, **gstError, *unsafe.Pointer)
	parseBuffering func(unsafe.Pointer, *int32)
	queryDuration  func(unsafe.Pointer, int32, *int64) int32
	queryPosition  func(unsafe.Pointer, int32, *int64) int32
	seek           func(unsafe.Pointer, float64, int32, uint32, int32, int64, int32, int64) int32
	callAsync      func(unsafe.Pointer, uintptr, uintptr, uintptr)
	caps           func(string) unsafe.Pointer
	setCaps        func(unsafe.Pointer, unsafe.Pointer)
	setCallbacks   func(unsafe.Pointer, *gstSinkCallbacks, uintptr, uintptr)
	maxBuffers     func(unsafe.Pointer, uint32)
	drop           func(unsafe.Pointer, int32)
	pullSample     func(unsafe.Pointer) unsafe.Pointer
	pullPreroll    func(unsafe.Pointer) unsafe.Pointer
	sampleCaps     func(unsafe.Pointer) unsafe.Pointer
	sampleBuffer   func(unsafe.Pointer) unsafe.Pointer
	mapBuffer      func(unsafe.Pointer, *gstMapInfo, uint32) int32
	unmapBuffer    func(unsafe.Pointer, *gstMapInfo)
	infoNew        func() *gstVideoInfo
	infoCaps       func(*gstVideoInfo, unsafe.Pointer) int32
	infoFree       func(*gstVideoInfo)
	valueInit      func(*gstValue, uintptr) *gstValue
	valueUnset     func(*gstValue)
	valueString    func(*gstValue, string)
	valueObject    func(*gstValue, unsafe.Pointer)
	valueBool      func(*gstValue, int32)
	valueDouble    func(*gstValue, float64)
	setProperty    func(unsafe.Pointer, string, *gstValue)
	errorFree      func(*gstError)
	free           func(unsafe.Pointer)
}

// These public GStreamer/GLib ABI layouts are stable on 64-bit Linux.
type gstValue struct {
	kind uintptr
	data [2]uint64
}
type gstError struct {
	domain  uint32
	code    int32
	message *byte
}
type gstMapInfo struct {
	memory         unsafe.Pointer
	flags          uint32
	data           *byte
	size, maxsize  uintptr
	user, reserved [4]uintptr
}
type gstVideoInfo struct {
	format                          unsafe.Pointer
	interlace, flags, width, height int32
	size                            uintptr
	views, chroma                   int32
	color                           [4]int32
	parN, parD, fpsN, fpsD          int32
	offset                          [4]uintptr
	stride                          [4]int32
}
type gstSinkCallbacks struct {
	eos, preroll, sample, newEvent, proposeAllocation uintptr
	reserved                                          [2]uintptr
}
type gstMessage struct {
	mini [64]byte
	kind uint32
}

type gstVideoMeta struct {
	flags                  uint32
	info, buffer           unsafe.Pointer
	frameFlags, format, id int32
	width, height, planes  uint32
	offset                 [4]uintptr
	stride                 [4]int32
}

var gstLive = struct {
	sync.RWMutex
	next    atomic.Uint64
	engines map[uintptr]*gstEngine
}{engines: make(map[uintptr]*gstEngine)}
var gstCallbacks struct {
	once         sync.Once
	sink         gstSinkCallbacks
	bus, restart uintptr
}

func loadGStreamer() error {
	gst.once.Do(func() {
		var libs []uintptr
		defer func() {
			if v := recover(); v != nil {
				gst.err = fmt.Errorf("%w: GStreamer: %v", ErrUnsupported, v)
			}
			if gst.err != nil {
				for _, lib := range libs {
					_ = purego.Dlclose(lib)
				}
			}
		}()
		load := func(name string) uintptr {
			lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if err != nil {
				panic(err)
			}
			libs = append(libs, lib)
			return lib
		}
		core := load("libgstreamer-1.0.so.0")
		purego.RegisterLibFunc(&gstCoreErrorQuark, core, "gst_core_error_quark")
		purego.RegisterLibFunc(&gstStreamErrorQuark, core, "gst_stream_error_quark")
		app := load("libgstapp-1.0.so.0")
		video := load("libgstvideo-1.0.so.0")
		object := load("libgobject-2.0.so.0")
		glib := load("libglib-2.0.so.0")
		for _, entry := range []struct {
			fn   any
			name string
		}{
			{&gst.init, "gst_init_check"}, {&gst.factory, "gst_element_factory_make"},
			{&gst.refSink, "gst_object_ref_sink"}, {&gst.unref, "gst_object_unref"}, {&gst.miniUnref, "gst_mini_object_unref"},
			{&gst.setState, "gst_element_set_state"}, {&gst.bus, "gst_element_get_bus"}, {&gst.busHandler, "gst_bus_set_sync_handler"},
			{&gst.parseError, "gst_message_parse_error"}, {&gst.parseBuffering, "gst_message_parse_buffering"},
			{&gst.queryDuration, "gst_element_query_duration"}, {&gst.queryPosition, "gst_element_query_position"},
			{&gst.seek, "gst_element_seek"}, {&gst.callAsync, "gst_element_call_async"}, {&gst.caps, "gst_caps_from_string"},
			{&gst.sampleCaps, "gst_sample_get_caps"}, {&gst.sampleBuffer, "gst_sample_get_buffer"},
			{&gst.mapBuffer, "gst_buffer_map"}, {&gst.unmapBuffer, "gst_buffer_unmap"},
		} {
			purego.RegisterLibFunc(entry.fn, core, entry.name)
		}
		for _, entry := range []struct {
			fn   any
			name string
		}{
			{&gst.setCaps, "gst_app_sink_set_caps"}, {&gst.setCallbacks, "gst_app_sink_set_callbacks"},
			{&gst.maxBuffers, "gst_app_sink_set_max_buffers"}, {&gst.drop, "gst_app_sink_set_drop"},
			{&gst.pullSample, "gst_app_sink_pull_sample"}, {&gst.pullPreroll, "gst_app_sink_pull_preroll"},
		} {
			purego.RegisterLibFunc(entry.fn, app, entry.name)
		}
		purego.RegisterLibFunc(&gst.infoNew, video, "gst_video_info_new")
		purego.RegisterLibFunc(&gst.infoCaps, video, "gst_video_info_from_caps")
		purego.RegisterLibFunc(&gst.infoFree, video, "gst_video_info_free")
		purego.RegisterLibFunc(&gstVideoMetaForBuffer, video, "gst_buffer_get_video_meta")
		for _, entry := range []struct {
			fn   any
			name string
		}{
			{&gst.valueInit, "g_value_init"}, {&gst.valueUnset, "g_value_unset"},
			{&gst.valueString, "g_value_set_string"}, {&gst.valueObject, "g_value_set_object"},
			{&gst.valueBool, "g_value_set_boolean"}, {&gst.valueDouble, "g_value_set_double"},
			{&gst.setProperty, "g_object_set_property"},
		} {
			purego.RegisterLibFunc(entry.fn, object, entry.name)
		}
		purego.RegisterLibFunc(&gst.errorFree, glib, "g_error_free")
		purego.RegisterLibFunc(&gst.free, glib, "g_free")
		var detail *gstError
		if gst.init(nil, nil, &detail) == 0 {
			gst.err = fmt.Errorf("%w: GStreamer: %s", ErrUnsupported, gstErrorText(detail))
		}
	})
	return gst.err
}

func gstErrorText(detail *gstError) string {
	if detail == nil {
		return "unknown media error"
	}
	defer gst.errorFree(detail)
	if detail.message == nil {
		return "unknown media error"
	}
	n := 0
	for n < 1<<20 && *(*byte)(unsafe.Add(unsafe.Pointer(detail.message), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(detail.message, n))
}

type gstEngine struct {
	pipeline, sink, bus    unsafe.Pointer
	info                   *gstVideoInfo
	id                     uintptr
	temp                   string
	mu                     sync.Mutex
	control                sync.Mutex // serializes UI controls, async controls and Close
	wake                   func()
	state                  State
	failure                error
	closed, playing, loop  bool
	rate                   float64
	pending, shown         []byte
	width, height          int
	sequence, consumed     uint64
	seekPending            bool
	seekAt                 time.Duration
	buffering, live        bool
	restart, controlQueued bool
	callbacks              sync.RWMutex
}

func defaultOpen(s Source) (Engine, error) {
	if err := loadGStreamer(); err != nil {
		return nil, err
	}
	e := &gstEngine{state: Loading, rate: 1, id: uintptr(gstLive.next.Add(1))}
	uri := s.URL
	if s.Path != "" {
		path, err := filepath.Abs(s.Path)
		if err != nil {
			return nil, err
		}
		uri = (&url.URL{Scheme: "file", Path: path}).String()
	} else if len(s.Data) != 0 {
		f, err := os.CreateTemp("", "viva-video-*")
		if err != nil {
			return nil, err
		}
		e.temp = f.Name()
		_, err = f.Write(s.Data)
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(e.temp)
			return nil, err
		}
		uri = (&url.URL{Scheme: "file", Path: e.temp}).String()
	}
	if uri == "" {
		return nil, errors.New("video: no source")
	}
	e.pipeline = gst.factory("playbin", "")
	e.sink = gst.factory("appsink", "")
	if e.pipeline != nil {
		gst.refSink(e.pipeline)
	}
	if e.sink != nil {
		gst.refSink(e.sink)
	}
	if e.pipeline == nil || e.sink == nil {
		_ = e.Close()
		return nil, fmt.Errorf("%w: install GStreamer playback and app plugins", ErrUnsupported)
	}
	gstLive.Lock()
	gstLive.engines[e.id] = e
	gstLive.Unlock()
	e.info = gst.infoNew()
	gstCallbacks.once.Do(func() {
		gstCallbacks.sink.preroll = purego.NewCallback(func(sink unsafe.Pointer, id uintptr) int32 { return gstReceive(sink, id, true) })
		gstCallbacks.sink.sample = purego.NewCallback(func(sink unsafe.Pointer, id uintptr) int32 { return gstReceive(sink, id, false) })
		gstCallbacks.bus = purego.NewCallback(gstBusMessage)
		gstCallbacks.restart = purego.NewCallback(func(_ unsafe.Pointer, id uintptr) {
			if e := gstLookup(id); e != nil {
				e.applyControl()
			}
		})
	})
	caps := gst.caps("video/x-raw,format=BGRx")
	gst.setCaps(e.sink, caps)
	gst.miniUnref(caps)
	gst.maxBuffers(e.sink, 1)
	gst.drop(e.sink, 1)
	e.boolean(e.sink, "enable-last-sample", false)
	gst.setCallbacks(e.sink, &gstCallbacks.sink, e.id, 0)
	e.object(e.pipeline, "video-sink", e.sink)
	e.string(e.pipeline, "uri", uri)
	e.bus = gst.bus(e.pipeline)
	gst.busHandler(e.bus, gstCallbacks.bus, e.id, 0)
	result := gst.setState(e.pipeline, gstPaused)
	if result == 0 {
		_, failure := e.State()
		_ = e.Close()
		if failure != nil {
			return nil, failure
		}
		return nil, errors.New("video: GStreamer could not load the source; check its codec plugins")
	}
	e.mu.Lock()
	e.live = result == 3 // GST_STATE_CHANGE_NO_PREROLL
	e.mu.Unlock()
	return e, nil
}

func gstLookup(id uintptr) *gstEngine {
	gstLive.RLock()
	e := gstLive.engines[id]
	gstLive.RUnlock()
	return e
}

func gstReceive(sink unsafe.Pointer, id uintptr, preroll bool) int32 {
	e := gstLookup(id)
	if e == nil {
		return -2
	}
	e.callbacks.RLock()
	defer e.callbacks.RUnlock()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return -2
	}
	info := e.info
	e.mu.Unlock()
	if info == nil {
		return -2
	}
	var sample unsafe.Pointer
	if preroll {
		sample = gst.pullPreroll(sink)
	} else {
		sample = gst.pullSample(sink)
	}
	if sample == nil {
		return 0
	}
	defer gst.miniUnref(sample)
	if gst.infoCaps(info, gst.sampleCaps(sample)) == 0 {
		e.fail(errors.New("video: invalid GStreamer video caps"))
		return -5
	}
	w, h, stride := int(info.width), int(info.height), int(info.stride[0])
	buffer := gst.sampleBuffer(sample)
	offset := info.offset[0]
	if meta := gstVideoMetaForBuffer(buffer); meta != nil && meta.planes > 0 {
		stride = int(meta.stride[0])
		offset = meta.offset[0]
	}
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || w*h > (64<<20)/4 || stride < w*4 {
		e.fail(errors.New("video: decoded picture exceeds the 64 MiB frame limit"))
		return -5
	}
	var mapped gstMapInfo
	if gst.mapBuffer(buffer, &mapped, 1) == 0 {
		e.fail(errors.New("video: could not map GStreamer picture"))
		return -5
	}
	defer gst.unmapBuffer(buffer, &mapped)
	need := uintptr((h-1)*stride + w*4)
	if offset > mapped.size || need > mapped.size-offset || mapped.data == nil {
		e.fail(errors.New("video: truncated GStreamer picture"))
		return -5
	}
	e.mu.Lock()
	if e.closed || e.failure != nil {
		e.mu.Unlock()
		return -2
	}
	length := w * h * 4
	if cap(e.pending) < length {
		e.pending = make([]byte, length)
	} else {
		e.pending = e.pending[:length]
	}
	pixels := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(mapped.data), offset)), int(need))
	copyOpaqueBGRX(e.pending, pixels, w, h, stride)
	e.width, e.height = w, h
	e.sequence++
	if e.buffering {
		e.state = Buffering
	} else {
		e.state = Ready
	}
	e.mu.Unlock()
	e.notify()
	return 0
}

func copyOpaqueBGRX(dst, src []byte, width, height, stride int) {
	rowBytes := width * 4
	for y := 0; y < height; y++ {
		row := dst[y*rowBytes : (y+1)*rowBytes]
		copy(row, src[y*stride:y*stride+rowBytes])
		for x := 3; x < rowBytes; x += 4 {
			row[x] = 0xff
		}
	}
}

func gstBusMessage(_ unsafe.Pointer, message unsafe.Pointer, id uintptr) int32 {
	e := gstLookup(id)
	if e != nil {
		switch (*gstMessage)(message).kind {
		case 1: // EOS; seeking from the streaming thread would deadlock.
			e.mu.Lock()
			loop := e.loop && !e.closed
			e.restart = loop
			if !loop {
				e.state = Ended
				e.playing = false
			}
			e.mu.Unlock()
			if loop {
				e.queueControl()
			}
			e.notify()
		case 2: // ERROR
			var detail *gstError
			var debug unsafe.Pointer
			gst.parseError(message, &detail, &debug)
			if debug != nil {
				gst.free(debug)
			}
			// Keep unavailable system codecs distinguishable from corrupt
			// media, without depending on the user's message language.
			unsupported := detail != nil && ((detail.domain == gstCoreErrorQuark() && detail.code == 12) || (detail.domain == gstStreamErrorQuark() && detail.code == 6))
			text := gstErrorText(detail)
			if unsupported {
				e.fail(fmt.Errorf("%w: %s", ErrUnsupported, text))
			} else {
				e.fail(fmt.Errorf("video: %s", text))
			}
		case 1 << 5: // BUFFERING
			var percent int32
			gst.parseBuffering(message, &percent)
			e.mu.Lock()
			if !e.closed && e.failure == nil && !e.live {
				e.buffering = percent < 100
				if percent < 100 {
					e.state = Buffering
				} else if e.sequence != 0 {
					e.state = Ready
				}
			}
			e.mu.Unlock()
			e.queueControl()
			e.notify()
		case 1 << 21: // ASYNC_DONE: a paused seek or initial preroll completed.
			e.mu.Lock()
			pending := e.seekPending && !e.closed
			e.mu.Unlock()
			if pending {
				e.queueControl()
			}
			e.notify()
		}
	}
	gst.miniUnref(message)
	return 0 // DROP: no unconsumed bus queue grows while the player is paused.
}

func (e *gstEngine) queueControl() {
	e.mu.Lock()
	if e.closed || e.controlQueued {
		e.mu.Unlock()
		return
	}
	e.controlQueued = true
	// Hold a native reference while handing work off: Close may retire the
	// engine before GStreamer's async callback starts.
	pipeline := gst.refSink(e.pipeline)
	e.mu.Unlock()
	gst.callAsync(pipeline, gstCallbacks.restart, e.id, 0)
	gst.unref(pipeline)
}

// A bus handler runs on the posting thread, which may be a streaming thread.
// State changes and flushing seeks must run elsewhere. Read the latest intent
// after taking control, so an old buffering callback cannot undo Pause or Close.
func (e *gstEngine) applyControl() {
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	e.controlQueued = false
	if e.closed || e.failure != nil {
		e.mu.Unlock()
		return
	}
	seek := e.seekPending && e.sequence != 0
	at, rate := e.seekAt, e.rate
	if e.restart {
		if e.loop {
			seek, at = true, 0
		} else {
			e.state, e.playing = Ended, false
		}
		e.restart = false
	}
	if seek {
		e.seekPending = false
	}
	state := int32(gstPaused)
	if e.playing && !e.buffering {
		state = gstPlaying
	}
	e.mu.Unlock()
	if seek && gst.seek(e.pipeline, rate, gstTime, gstSeekFlush|gstSeekAccurate, gstSeekSet, int64(at), gstSeekNone, -1) == 0 {
		e.fail(errors.New("video: the source cannot seek or loop"))
		return
	}
	if gst.setState(e.pipeline, state) == 0 {
		e.fail(errors.New("video: GStreamer could not change playback state"))
	}
}

func (e *gstEngine) notify() {
	e.mu.Lock()
	wake := e.wake
	if e.closed {
		wake = nil
	}
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}
func (e *gstEngine) fail(err error) {
	e.mu.Lock()
	if !e.closed && e.failure == nil {
		e.failure = err
		e.state = Failed
		e.playing = false
	}
	e.mu.Unlock()
	e.notify()
}
func (e *gstEngine) SetWake(wake func()) {
	e.mu.Lock()
	e.wake = wake
	ready := e.state != Loading || e.sequence != 0 && e.consumed == 0
	e.mu.Unlock()
	if ready {
		e.notify()
	}
}
func (e *gstEngine) Interval() time.Duration { return 0 }
func (e *gstEngine) State() (State, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state, e.failure
}
func (e *gstEngine) Size() (int, int) { e.mu.Lock(); defer e.mu.Unlock(); return e.width, e.height }
func (e *gstEngine) Frame() (Picture, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.sequence == 0 {
		return Picture{}, false, false
	}
	changed := e.sequence != e.consumed
	if changed {
		e.pending, e.shown = e.shown, e.pending
		e.consumed = e.sequence
	}
	return Picture{ID: uint64(e.id), W: e.width, H: e.height, Pix: e.shown, Stride: e.width * 4}, changed, true
}
func (e *gstEngine) Duration() time.Duration {
	e.control.Lock()
	defer e.control.Unlock()
	return e.durationLocked()
}
func (e *gstEngine) durationLocked() time.Duration {
	var d int64
	e.mu.Lock()
	pipeline, closed := e.pipeline, e.closed
	e.mu.Unlock()
	if !closed && pipeline != nil && gst.queryDuration(pipeline, gstTime, &d) != 0 && d > 0 {
		return time.Duration(d)
	}
	return 0
}
func (e *gstEngine) Position() time.Duration {
	e.control.Lock()
	defer e.control.Unlock()
	return e.positionLocked()
}
func (e *gstEngine) positionLocked() time.Duration {
	var d int64
	e.mu.Lock()
	pipeline, closed := e.pipeline, e.closed
	e.mu.Unlock()
	if !closed && pipeline != nil && gst.queryPosition(pipeline, gstTime, &d) != 0 && d > 0 {
		return time.Duration(d)
	}
	return 0
}
func (e *gstEngine) Playing() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.playing && !e.closed }
func (e *gstEngine) Play() {
	e.mu.Lock()
	if e.closed || e.failure != nil {
		e.mu.Unlock()
		return
	}
	ended := e.state == Ended
	e.playing = true
	e.mu.Unlock()
	if ended {
		e.Seek(0)
	}
	e.applyControl()
}
func (e *gstEngine) Pause() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.playing = false
	e.mu.Unlock()
	e.applyControl()
}
func (e *gstEngine) Seek(at time.Duration) {
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return
	}
	if d := e.durationLocked(); d > 0 {
		at = min(at, d)
	}
	e.mu.Lock()
	rate := e.rate
	if e.sequence == 0 {
		e.seekPending = true
		e.seekAt = max(0, at)
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()
	if gst.seek(e.pipeline, rate, gstTime, gstSeekFlush|gstSeekAccurate, gstSeekSet, int64(max(0, at)), gstSeekNone, -1) != 0 {
		e.mu.Lock()
		if e.failure == nil && !e.buffering {
			e.state = Ready
		}
		e.mu.Unlock()
	}
}
func (e *gstEngine) SetLoop(loop bool) { e.mu.Lock(); e.loop = loop; e.mu.Unlock() }
func (e *gstEngine) SetRate(rate float64) {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return
	}
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.rate = rate
	if e.sequence == 0 {
		if !e.seekPending {
			e.seekAt = 0
		}
		e.seekPending = true
		e.mu.Unlock()
		return
	}
	pipeline := e.pipeline
	e.mu.Unlock()
	at := e.positionLocked()
	if pipeline != nil && gst.seek(pipeline, rate, gstTime, gstSeekFlush|gstSeekAccurate, gstSeekSet, int64(max(0, at)), gstSeekNone, -1) == 0 {
		e.mu.Lock()
		if e.failure == nil && !e.buffering {
			e.state = Ready
		}
		e.mu.Unlock()
	}
}
func (e *gstEngine) SetVolume(volume float64) {
	if math.IsNaN(volume) {
		return
	}
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	pipeline, closed := e.pipeline, e.closed
	e.mu.Unlock()
	if !closed && pipeline != nil {
		e.number(pipeline, "volume", max(0, min(1, volume)))
	}
}
func (e *gstEngine) SetMuted(muted bool) {
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	pipeline, closed := e.pipeline, e.closed
	e.mu.Unlock()
	if !closed && pipeline != nil {
		e.boolean(pipeline, "mute", muted)
	}
}
func (e *gstEngine) Close() error {
	e.control.Lock()
	defer e.control.Unlock()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	e.wake = nil
	e.playing = false
	e.state = Ended
	e.failure = nil
	pipeline, sink, bus, info := e.pipeline, e.sink, e.bus, e.info
	e.mu.Unlock()
	if pipeline != nil {
		gst.setState(pipeline, gstNull)
	}
	if bus != nil {
		gst.busHandler(bus, 0, 0, 0)
		gst.unref(bus)
	}
	if sink != nil {
		gst.setCallbacks(sink, &gstSinkCallbacks{}, 0, 0)
	}
	e.callbacks.Lock()
	defer e.callbacks.Unlock()
	gstLive.Lock()
	delete(gstLive.engines, e.id)
	gstLive.Unlock()
	if pipeline != nil {
		gst.unref(pipeline)
	}
	if sink != nil {
		gst.unref(sink)
	}
	e.mu.Lock()
	e.pipeline, e.sink, e.bus, e.info = nil, nil, nil, nil
	e.pending, e.shown = nil, nil
	e.width, e.height = 0, 0
	e.mu.Unlock()
	if info != nil {
		gst.infoFree(info)
	}
	if e.temp != "" {
		return os.Remove(e.temp)
	}
	return nil
}

func (e *gstEngine) string(object unsafe.Pointer, name, text string) {
	var v gstValue
	gst.valueInit(&v, 64)
	gst.valueString(&v, text)
	gst.setProperty(object, name, &v)
	gst.valueUnset(&v)
}
func (e *gstEngine) object(object unsafe.Pointer, name string, value unsafe.Pointer) {
	var v gstValue
	gst.valueInit(&v, 80)
	gst.valueObject(&v, value)
	gst.setProperty(object, name, &v)
	gst.valueUnset(&v)
}
func (e *gstEngine) boolean(object unsafe.Pointer, name string, value bool) {
	var v gstValue
	gst.valueInit(&v, 20)
	var b int32
	if value {
		b = 1
	}
	gst.valueBool(&v, b)
	gst.setProperty(object, name, &v)
	gst.valueUnset(&v)
}
func (e *gstEngine) number(object unsafe.Pointer, name string, value float64) {
	var v gstValue
	gst.valueInit(&v, 60)
	gst.valueDouble(&v, value)
	gst.setProperty(object, name, &v)
	gst.valueUnset(&v)
}
