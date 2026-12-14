//go:build js && wasm

package audio

import (
	"errors"
	"io"
	"math"
	"sync"
	"syscall/js"
	"unsafe"
)

// A browser captures through getUserMedia: the user's microphone arrives as a
// MediaStream, and a ScriptProcessorNode pulls fixed-size blocks from it. This
// backend converts those blocks to the stream's 16-bit frames and hands them to
// the capture ring; a page without getUserMedia, or a browser that will not
// open the context at the stream's rate, reports no input.
type webInput struct {
	ctx       js.Value
	processor js.Value
	stream    js.Value
	onAudio   js.Func
	mu        sync.Mutex
	cond      *sync.Cond
	queue     []byte
	channels  int
	rate      int
	closed    bool
	released  bool
}

// webInputBlockFrames is the capture block: about 85 ms at 48 kHz.
const webInputBlockFrames = 4096

func platformInputDevice(format Format) (inputDevice, error) {
	media := js.Global().Get("navigator").Get("mediaDevices")
	if media.IsUndefined() || media.IsNull() || media.Get("getUserMedia").Type() != js.TypeFunction {
		return nil, ErrInputUnsupported
	}
	constraints := js.Global().Get("Object").New()
	audio := js.Global().Get("Object").New()
	audio.Set("channelCount", format.Channels)
	audio.Set("sampleRate", format.SampleRate)
	// A captured microphone must arrive as it was recorded: the remote side
	// does its own processing.
	audio.Set("echoCancellation", false)
	audio.Set("noiseSuppression", false)
	audio.Set("autoGainControl", false)
	constraints.Set("audio", audio)
	stream, err := awaitJS(media.Call("getUserMedia", constraints))
	if err != nil {
		return nil, ErrInputUnsupported
	}
	constructor := js.Global().Get("AudioContext")
	if constructor.Type() != js.TypeFunction {
		constructor = js.Global().Get("webkitAudioContext")
	}
	if constructor.Type() != js.TypeFunction {
		stopStream(stream)
		return nil, ErrInputUnsupported
	}
	options := js.Global().Get("Object").New()
	options.Set("sampleRate", float64(format.SampleRate))
	ctx, err := constructAudioContext(constructor, options)
	if err != nil || int(ctx.Get("sampleRate").Float()+0.5) != format.SampleRate {
		if !ctx.IsUndefined() && !ctx.IsNull() {
			ctx.Call("close")
		}
		stopStream(stream)
		return nil, ErrInputUnsupported
	}
	source := ctx.Call("createMediaStreamSource", stream)
	processor := ctx.Call("createScriptProcessor", webInputBlockFrames, 1, 1)
	if processor.IsUndefined() || processor.IsNull() {
		ctx.Call("close")
		stopStream(stream)
		return nil, ErrInputUnsupported
	}
	in := &webInput{ctx: ctx, processor: processor, stream: stream, channels: format.Channels, rate: format.SampleRate}
	in.cond = sync.NewCond(&in.mu)
	in.onAudio = js.FuncOf(in.capture)
	processor.Set("onaudioprocess", in.onAudio)
	source.Call("connect", processor)
	// The node only runs while it reaches the destination; a muted gain keeps
	// the microphone out of the speakers.
	gain := ctx.Call("createGain")
	gain.Get("gain").Set("value", 0.0)
	processor.Call("connect", gain)
	gain.Call("connect", ctx.Get("destination"))
	ctx.Call("resume")
	return in, nil
}

// awaitJS waits for one promise on the capture goroutine. getUserMedia is the
// only promise here, and the audio run goroutine is the right place to wait:
// the page's event loop keeps delivering while a Go goroutine blocks.
func awaitJS(promise js.Value) (result js.Value, err error) {
	done := make(chan struct{})
	var once sync.Once
	finish := func(value js.Value, failure error) {
		once.Do(func() {
			result, err = value, failure
			close(done)
		})
	}
	var then, catch js.Func
	then = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var value js.Value
		if len(args) > 0 {
			value = args[0]
		}
		then.Release()
		catch.Release()
		finish(value, nil)
		return nil
	})
	catch = js.FuncOf(func(_ js.Value, args []js.Value) any {
		then.Release()
		catch.Release()
		finish(js.Value{}, errors.New("audio: the microphone is unavailable"))
		return nil
	})
	promise.Call("then", then).Call("catch", catch)
	<-done
	return result, err
}

// capture converts one microphone block to 16-bit frames. It runs on the
// page's thread, so it only copies bytes and wakes a waiting reader.
func (in *webInput) capture(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return nil
	}
	data := args[0].Get("inputBuffer")
	frames := data.Get("length").Int()
	channel := data.Call("getChannelData", 0)
	// The block is float32 samples; copy it the way the output backend does,
	// one byte copy instead of a JavaScript call per sample.
	raw := make([]byte, frames*4)
	view := js.Global().Get("Uint8Array").New(channel.Get("buffer"), channel.Get("byteOffset"), len(raw))
	js.CopyBytesToGo(raw, view)
	samples := unsafe.Slice((*float32)(unsafe.Pointer(&raw[0])), frames)
	in.mu.Lock()
	if in.closed {
		in.mu.Unlock()
		return nil
	}
	pcm := make([]byte, frames*2*in.channels)
	for frame := 0; frame < frames; frame++ {
		value := float64(samples[frame])
		if value > 1 {
			value = 1
		} else if value < -1 {
			value = -1
		}
		sample := uint16(int16(math.Round(value * 32767)))
		for copyIndex := 0; copyIndex < in.channels; copyIndex++ {
			offset := (frame*in.channels + copyIndex) * 2
			pcm[offset] = byte(sample)
			pcm[offset+1] = byte(sample >> 8)
		}
	}
	// Keep at most half a second; a caller that stopped reading loses the
	// oldest frames, as the capture contract says.
	maxBytes := in.rate / 2 * in.channels * 2
	in.queue = append(in.queue, pcm...)
	if len(in.queue) > maxBytes {
		in.queue = append(in.queue[:0], in.queue[len(in.queue)-maxBytes:]...)
	}
	in.mu.Unlock()
	in.cond.Broadcast()
	return nil
}

// read waits for captured frames and copies whole ones.
func (in *webInput) read(pcm []byte) (int, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for len(in.queue) == 0 && !in.closed {
		in.cond.Wait()
	}
	if in.closed && len(in.queue) == 0 {
		return 0, io.EOF
	}
	align := 2 * in.channels
	n := min(len(pcm), len(in.queue))
	n -= n % align
	copy(pcm, in.queue[:n])
	in.queue = append(in.queue[:0], in.queue[n:]...)
	return n, nil
}

// stop ends capture and unblocks a reader. It is safe to call more than once,
// from any goroutine.
func (in *webInput) stop() {
	in.mu.Lock()
	in.closed = true
	release := !in.released
	in.released = true
	in.mu.Unlock()
	in.cond.Broadcast()
	if !release {
		return
	}
	in.processor.Set("onaudioprocess", js.Undefined())
	in.processor.Call("disconnect")
	stopStream(in.stream)
	in.ctx.Call("close")
	in.onAudio.Release()
}

func (in *webInput) close() { in.stop() }

// stopStream stops every track a MediaStream holds, which turns the
// microphone indicator off.
func stopStream(stream js.Value) {
	tracks := stream.Call("getTracks")
	for index := 0; index < tracks.Length(); index++ {
		tracks.Index(index).Call("stop")
	}
}
