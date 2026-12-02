package audio

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
)

type stubOutputDevice struct {
	mu     sync.Mutex
	played []byte
	wrote  chan struct{}
	closed bool
	err    error
}

func (d *stubOutputDevice) Write(pcm []byte) error {
	d.mu.Lock()
	if d.err != nil {
		err := d.err
		d.mu.Unlock()
		return err
	}
	d.played = append(d.played, pcm...)
	d.mu.Unlock()
	if d.wrote != nil {
		select {
		case d.wrote <- struct{}{}:
		default:
		}
	}
	return nil
}

func (d *stubOutputDevice) Close() {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
}

type stubInputDevice struct {
	chunks [][]byte
	stopCh chan struct{}
	once   sync.Once
	mu     sync.Mutex
	closed bool
}

func newStubInputDevice(chunks ...[]byte) *stubInputDevice {
	return &stubInputDevice{
		chunks: chunks,
		stopCh: make(chan struct{}),
	}
}

func (d *stubInputDevice) Read(pcm []byte) (int, error) {
	if len(d.chunks) > 0 {
		chunk := d.chunks[0]
		d.chunks = d.chunks[1:]
		return copy(pcm, chunk), nil
	}
	<-d.stopCh
	return 0, io.EOF
}

func (d *stubInputDevice) Stop() {
	d.once.Do(func() { close(d.stopCh) })
}

func (d *stubInputDevice) Close() {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
}

func TestUseOutputPlaysAndReleases(t *testing.T) {
	dev := &stubOutputDevice{wrote: make(chan struct{}, 1)}
	var gotFormat Format
	release := UseOutput(func(format Format) (OutputDevice, error) {
		gotFormat = format
		return dev, nil
	})
	t.Cleanup(release)

	wantFormat := Format{SampleRate: 48000, Channels: 2}
	out, err := Open(wantFormat)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	samples := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	if n, err := out.Write(samples); err != nil || n != len(samples) {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(samples))
	}
	<-dev.wrote
	if err := out.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if gotFormat != wantFormat {
		t.Fatalf("format = %+v, want %+v", gotFormat, wantFormat)
	}
	dev.mu.Lock()
	played := append([]byte(nil), dev.played...)
	closed := dev.closed
	dev.mu.Unlock()
	if !bytes.Equal(played, samples) {
		t.Fatalf("played = %v, want %v", played, samples)
	}
	if !closed {
		t.Fatal("output device was not closed")
	}

	// A newer binding is not removed when an older release runs again.
	boom := errors.New("custom output failure")
	release2 := UseOutput(func(Format) (OutputDevice, error) { return nil, boom })
	t.Cleanup(release2)
	release()
	release()
	if _, err := Open(wantFormat); !errors.Is(err, boom) {
		t.Fatalf("Open with newer binding = %v, want %v", err, boom)
	}

	// Nil device without error becomes ErrUnsupported; panics turn into errors.
	release3 := UseOutput(func(Format) (OutputDevice, error) { return nil, nil })
	t.Cleanup(release3)
	if _, err := Open(wantFormat); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Open returning (nil, nil) = %v, want ErrUnsupported", err)
	}
	release4 := UseOutput(func(Format) (OutputDevice, error) { panic("driver exploded") })
	t.Cleanup(release4)
	if _, err := Open(wantFormat); err == nil {
		t.Fatal("Open recovering panic returned nil error")
	}
}

func TestUseInputCapturesAndReleases(t *testing.T) {
	want := []byte{10, 20, 30, 40}
	dev := newStubInputDevice(want)
	var gotFormat Format
	release := UseInput(func(format Format) (InputDevice, error) {
		gotFormat = format
		return dev, nil
	})
	t.Cleanup(release)

	wantFormat := Format{SampleRate: 16000, Channels: 1}
	in, err := OpenInput(wantFormat)
	if err != nil {
		t.Fatalf("OpenInput: %v", err)
	}
	buf := make([]byte, len(want))
	if n, err := in.Read(buf); err != nil || n != len(want) {
		t.Fatalf("Read = (%d, %v), want (%d, nil)", n, err, len(want))
	}
	if !bytes.Equal(buf, want) {
		t.Fatalf("captured = %v, want %v", buf, want)
	}
	if err := in.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if gotFormat != wantFormat {
		t.Fatalf("format = %+v, want %+v", gotFormat, wantFormat)
	}
	dev.mu.Lock()
	closed := dev.closed
	dev.mu.Unlock()
	if !closed {
		t.Fatal("input device was not closed")
	}

	// Older release does not clear newer binding.
	boom := errors.New("custom input failure")
	release2 := UseInput(func(Format) (InputDevice, error) { return nil, boom })
	t.Cleanup(release2)
	release()
	release()
	if _, err := OpenInput(wantFormat); !errors.Is(err, boom) {
		t.Fatalf("OpenInput with newer binding = %v, want %v", err, boom)
	}

	// Nil device without error becomes ErrInputUnsupported; panics turn into errors.
	release3 := UseInput(func(Format) (InputDevice, error) { return nil, nil })
	t.Cleanup(release3)
	if _, err := OpenInput(wantFormat); !errors.Is(err, ErrInputUnsupported) {
		t.Fatalf("OpenInput returning (nil, nil) = %v, want ErrInputUnsupported", err)
	}
	release4 := UseInput(func(Format) (InputDevice, error) { panic("mic exploded") })
	t.Cleanup(release4)
	if _, err := OpenInput(wantFormat); err == nil {
		t.Fatal("OpenInput recovering panic returned nil error")
	}
}
