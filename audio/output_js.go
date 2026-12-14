//go:build js && wasm

package audio

import (
	"errors"
	"sync"
	"syscall/js"
	"unsafe"
)

// A browser has no audio device in Go's sense, but Web Audio plays a stream
// just the same. A ScriptProcessorNode pulls fixed-size blocks on the audio
// thread; this backend converts the stream's 16-bit frames, hands them to the
// node, and blocks while a second of sound is already waiting, so a network
// producer needs no buffer of its own.
//
// The context is created at the stream's own rate. Browsers that do not honor
// that option report no output rather than play at the wrong speed.
type webOutput struct {
	ctx       js.Value
	processor js.Value
	onAudio   js.Func

	mu      sync.Mutex
	cond    *sync.Cond
	queue   []float32 // interleaved frames at the stream's rate
	head    int
	closed  bool
	scratch []float32

	channels   int
	sampleRate int
}

// webBlockFrames is the ScriptProcessor block size: 4096 frames is about 85 ms
// at 48 kHz, short enough for a remote desktop and cheap enough per callback.
const webBlockFrames = 4096

// webQueueSeconds is how much sound may wait before write blocks.
const webQueueSeconds = 1

func platformDevice(format Format) (device, error) {
	constructor := js.Global().Get("AudioContext")
	if constructor.Type() != js.TypeFunction {
		constructor = js.Global().Get("webkitAudioContext")
	}
	if constructor.Type() != js.TypeFunction {
		return nil, ErrUnsupported
	}
	options := js.Global().Get("Object").New()
	options.Set("sampleRate", float64(format.SampleRate))
	ctx, err := constructAudioContext(constructor, options)
	if err != nil {
		return nil, ErrUnsupported
	}
	rate := int(ctx.Get("sampleRate").Float() + 0.5)
	if rate != format.SampleRate {
		// Playing at another rate would change pitch; no sound is the honest
		// outcome when the browser refuses the stream's own rate.
		ctx.Call("close")
		return nil, ErrUnsupported
	}
	processor := ctx.Call("createScriptProcessor", webBlockFrames, format.Channels, format.Channels)
	if processor.IsUndefined() || processor.IsNull() {
		ctx.Call("close")
		return nil, ErrUnsupported
	}
	out := &webOutput{
		ctx:        ctx,
		processor:  processor,
		channels:   format.Channels,
		sampleRate: format.SampleRate,
		scratch:    make([]float32, webBlockFrames),
	}
	out.cond = sync.NewCond(&out.mu)
	out.onAudio = js.FuncOf(out.audioProcess)
	processor.Set("onaudioprocess", out.onAudio)
	processor.Call("connect", ctx.Get("destination"))
	// A context created before any user gesture starts suspended; the forward
	// that opens it follows a click, so this usually takes effect.
	ctx.Call("resume")
	return out, nil
}

// constructAudioContext turns a JavaScript exception from the constructor into
// an error: a browser that does not accept the options has no output here.
func constructAudioContext(constructor, options js.Value) (ctx js.Value, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ctx, err = js.Value{}, errors.New("audio: the browser refused an audio context")
		}
	}()
	return constructor.New(options), nil
}

// audioProcess fills one block from the queue. It runs on the page's thread,
// so it only copies bytes and wakes a waiting writer.
func (out *webOutput) audioProcess(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return nil
	}
	buffer := args[0].Get("outputBuffer")
	frames := buffer.Get("length").Int()
	out.mu.Lock()
	available := (len(out.queue) - out.head) / out.channels
	filled := min(frames, available)
	for channel := 0; channel < out.channels; channel++ {
		data := buffer.Call("getChannelData", channel)
		if filled > 0 {
			for frame := 0; frame < filled; frame++ {
				out.scratch[frame] = out.queue[out.head+frame*out.channels+channel]
			}
			copyFloatsTo(data, out.scratch[:filled])
		}
		if filled < frames {
			data.Call("fill", 0, filled, frames)
		}
	}
	out.head += filled * out.channels
	if out.head > 0 && (out.head >= len(out.queue) || out.head*2 >= len(out.queue)) {
		copy(out.queue, out.queue[out.head:])
		out.queue = out.queue[:len(out.queue)-out.head]
		out.head = 0
	}
	out.mu.Unlock()
	out.cond.Broadcast()
	return nil
}

// copyFloatsTo writes src into a Float32Array.
func copyFloatsTo(dst js.Value, src []float32) {
	if len(src) == 0 {
		return
	}
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(&src[0])), len(src)*4)
	view := js.Global().Get("Uint8Array").New(len(bytes))
	js.CopyBytesToJS(view, bytes)
	dst.Call("set", js.Global().Get("Float32Array").New(view.Get("buffer")))
}

// write converts one chunk of the stream and waits for room in the queue. A
// suspended context produces no callbacks, so its sound is dropped instead of
// blocking the producer forever.
func (out *webOutput) write(pcm []byte) error {
	frames := len(pcm) / 2
	out.mu.Lock()
	defer out.mu.Unlock()
	if out.closed {
		return ErrClosed
	}
	maxFrames := out.sampleRate * webQueueSeconds
	for !out.closed && (len(out.queue)-out.head)/out.channels+frames > maxFrames {
		if out.state() != "running" {
			// No callback will drain the queue.
			return nil
		}
		out.cond.Wait()
	}
	if out.closed {
		return ErrClosed
	}
	if out.state() != "running" {
		out.ctx.Call("resume")
		return nil
	}
	for frame := 0; frame < frames; frame++ {
		for channel := 0; channel < out.channels; channel++ {
			offset := (frame*out.channels + channel) * 2
			sample := int16(uint16(pcm[offset]) | uint16(pcm[offset+1])<<8)
			out.queue = append(out.queue, float32(sample)/32768)
		}
	}
	return nil
}

// state returns the context's state. Asking must not wait, so this is only
// read where the answer decides between dropping and waiting.
func (out *webOutput) state() string {
	return out.ctx.Get("state").String()
}

func (out *webOutput) close() {
	out.mu.Lock()
	if out.closed {
		out.mu.Unlock()
		return
	}
	out.closed = true
	out.queue, out.head = nil, 0
	processor, ctx := out.processor, out.ctx
	out.mu.Unlock()
	out.cond.Broadcast()
	processor.Set("onaudioprocess", js.Undefined())
	processor.Call("disconnect")
	ctx.Call("close")
	out.onAudio.Release()
}
