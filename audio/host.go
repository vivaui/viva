package audio

import "sync"

// OutputDevice is an external host's PCM playback stream. Write plays
// interleaved signed 16-bit little-endian frames of the format given to
// OutputOpener and must copy pcm before returning because the ring buffer may
// reuse it afterwards. Write should block while the device already holds
// enough audio. Write and Close run serially on a goroutine locked to one OS
// thread.
type OutputDevice interface {
	Write(pcm []byte) error
	Close()
}

// OutputOpener opens an external host's default audio output stream for format.
type OutputOpener func(format Format) (OutputDevice, error)

// InputDevice is an external host's PCM capture stream. Read fills pcm with
// interleaved signed 16-bit little-endian frames of the format given to
// InputOpener. Read and Close run serially on a goroutine locked to one OS
// thread; Stop may be called from any goroutine to unblock Read.
type InputDevice interface {
	Read(pcm []byte) (int, error)
	Stop()
	Close()
}

// InputOpener opens an external host's default audio input stream for format.
type InputOpener func(format Format) (InputDevice, error)

type outputBinding struct {
	open OutputOpener
}

type inputBinding struct {
	open InputOpener
}

var externalOutput struct {
	sync.RWMutex
	current *outputBinding
}

var externalInput struct {
	sync.RWMutex
	current *inputBinding
}

// UseOutput installs an external host's audio output opener for future Open
// calls. Passing nil restores the built-in platform output. The returned
// release function is idempotent and cannot remove a newer registration.
func UseOutput(opener OutputOpener) func() {
	b := &outputBinding{open: opener}
	externalOutput.Lock()
	externalOutput.current = b
	externalOutput.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalOutput.Lock()
			if externalOutput.current == b {
				externalOutput.current = nil
			}
			externalOutput.Unlock()
		})
	}
}

// UseInput installs an external host's audio input opener for future OpenInput
// calls. Passing nil restores the built-in platform input. The returned
// release function is idempotent and cannot remove a newer registration.
func UseInput(opener InputOpener) func() {
	b := &inputBinding{open: opener}
	externalInput.Lock()
	externalInput.current = b
	externalInput.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalInput.Lock()
			if externalInput.current == b {
				externalInput.current = nil
			}
			externalInput.Unlock()
		})
	}
}

func selectedOutputOpener() OutputOpener {
	externalOutput.RLock()
	defer externalOutput.RUnlock()
	if b := externalOutput.current; b != nil {
		return b.open
	}
	return nil
}

func selectedInputOpener() InputOpener {
	externalInput.RLock()
	defer externalInput.RUnlock()
	if b := externalInput.current; b != nil {
		return b.open
	}
	return nil
}

type hostOutputDevice struct {
	dev OutputDevice
}

func (d hostOutputDevice) write(pcm []byte) error { return d.dev.Write(pcm) }
func (d hostOutputDevice) close()                 { d.dev.Close() }

type hostInputDevice struct {
	dev InputDevice
}

func (d hostInputDevice) read(pcm []byte) (int, error) { return d.dev.Read(pcm) }
func (d hostInputDevice) stop()                        { d.dev.Stop() }
func (d hostInputDevice) close()                       { d.dev.Close() }
