//go:build windows && (amd64 || arm64)

package media

import (
	"errors"
	"os"
	"testing"
)

// splitAccessUnits splits an Annex B stream at AUD NAL units, returning one
// access unit per picture.
func splitAccessUnits(data []byte) [][]byte {
	type nal struct {
		start, end int
		typ        byte
	}
	var nals []nal
	for i := 0; i+3 <= len(data); {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			start := i
			off := i + 3
			if i > 0 && data[i-1] == 0 {
				start = i - 1
				off = i + 3
			}
			nalType := data[off] & 0x1f
			nals = append(nals, nal{start: start, end: -1, typ: nalType})
			i = off + 1
			continue
		}
		i++
	}
	for i := range nals {
		if i+1 < len(nals) {
			nals[i].end = nals[i+1].start
		} else {
			nals[i].end = len(data)
		}
	}
	var units [][]byte
	for i := range nals {
		if nals[i].typ == 9 {
			if i > 0 {
				// previous unit runs from its first NAL start to here
			}
			units = append(units, nil)
		}
		if len(units) > 0 {
			u := &units[len(units)-1]
			*u = append(*u, data[nals[i].start:nals[i].end]...)
		}
	}
	return units
}

func TestH264StreamDecoder(t *testing.T) {
	data, err := os.ReadFile("testdata/stream.h264")
	if err != nil {
		t.Fatal(err)
	}
	units := splitAccessUnits(data)
	if len(units) < 2 {
		t.Fatalf("fixture has %d access units", len(units))
	}
	dec, err := NewH264StreamDecoder(64, 64)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			t.Skipf("no H.264 stream decoder: %v", err)
		}
		t.Fatalf("NewH264StreamDecoder: %v", err)
	}
	defer dec.Close()
	var picture StreamPicture
	decoded := 0
	for i, au := range units {
		pic, ok, err := dec.Decode(au, Rect{Width: 64, Height: 64})
		if err != nil {
			t.Fatalf("Decode unit %d: %v", i, err)
		}
		if ok {
			decoded++
			picture = pic
			if pic.W != 64 || pic.H != 64 {
				t.Fatalf("picture = %dx%d, want 64x64", pic.W, pic.H)
			}
			if pic.Updated != (Rect{Width: 64, Height: 64}) {
				t.Fatalf("updated = %+v, want 64x64 at 0,0", pic.Updated)
			}
		}
	}
	if decoded == 0 {
		t.Fatal("no picture decoded from 8 access units")
	}
	if picture.Handle == 0 || picture.ID == 0 || picture.W != 64 || picture.H != 64 {
		t.Fatalf("last picture = %+v", picture)
	}
	if err := dec.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := dec.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, ok, err := dec.Decode(units[0], Rect{Width: 64, Height: 64}); ok || err != nil {
		t.Fatalf("Decode after Close = ok=%v err=%v, want false nil", ok, err)
	}
}

func TestH264StreamDecoderPartialSurface(t *testing.T) {
	data, err := os.ReadFile("testdata/stream.h264")
	if err != nil {
		t.Fatal(err)
	}
	units := splitAccessUnits(data)
	dec, err := NewH264StreamDecoder(128, 128)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			t.Skipf("no H.264 stream decoder: %v", err)
		}
		t.Fatalf("NewH264StreamDecoder: %v", err)
	}
	defer dec.Close()
	var last StreamPicture
	decoded := 0
	for i, au := range units {
		pic, ok, err := dec.Decode(au, Rect{X: 32, Y: 32, Width: 64, Height: 64})
		if err != nil {
			t.Fatalf("Decode unit %d: %v", i, err)
		}
		if ok {
			decoded++
			last = pic
			if pic.Updated != (Rect{X: 32, Y: 32, Width: 64, Height: 64}) {
				t.Fatalf("updated = %+v, want 64x64 at 32,32", pic.Updated)
			}
		}
	}
	if decoded == 0 || last.Handle == 0 {
		t.Fatalf("decoded %d, last %+v", decoded, last)
	}
}

func TestH264StreamDecoderReadPixels(t *testing.T) {
	data, err := os.ReadFile("testdata/stream.h264")
	if err != nil {
		t.Fatal(err)
	}
	units := splitAccessUnits(data)
	dec, err := NewH264StreamDecoder(128, 128)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			t.Skipf("no H.264 stream decoder: %v", err)
		}
		t.Fatalf("NewH264StreamDecoder: %v", err)
	}
	defer dec.Close()
	for i := 0; i < 4; i++ {
		if _, ok, err := dec.Decode(units[i], Rect{X: 32, Y: 32, Width: 64, Height: 64}); err != nil {
			t.Fatalf("red frame %d: %v", i, err)
		} else if !ok {
			t.Fatalf("red frame %d produced no picture", i)
		}
	}
	pixels := make([]byte, 128*128*4)
	if err := dec.ReadPixels(pixels, Rect{Width: 128, Height: 128}); err != nil {
		t.Fatalf("ReadPixels: %v", err)
	}
	pixel := func(x, y int) [4]byte {
		off := (y*128 + x) * 4
		return [4]byte{pixels[off], pixels[off+1], pixels[off+2], pixels[off+3]}
	}
	if got := pixel(48, 48); got[2] < 180 || got[1] > 80 || got[0] > 80 || got[3] != 0xFF {
		t.Fatalf("red pixel BGRA = %v, want red opaque", got)
	}
	if got := pixel(16, 16); got[0] > 40 || got[1] > 40 || got[2] > 40 || got[3] != 0xFF {
		t.Fatalf("outside pixel BGRA = %v, want opaque black", got)
	}
	// A sub-rectangle read starts at the rectangle's corner, not the surface's.
	sub := make([]byte, 4*4*4)
	if err := dec.ReadPixels(sub, Rect{X: 48, Y: 48, Width: 4, Height: 4}); err != nil {
		t.Fatalf("sub ReadPixels: %v", err)
	}
	if sub[2] < 180 || sub[1] > 80 || sub[0] > 80 {
		t.Fatalf("sub-rectangle pixel BGRA = %v, want red", sub[:4])
	}
	for i := 4; i < 8; i++ {
		if _, _, err := dec.Decode(units[i], Rect{Width: 128, Height: 128}); err != nil {
			t.Fatalf("green frame %d: %v", i, err)
		}
	}
	if err := dec.ReadPixels(pixels, Rect{Width: 128, Height: 128}); err != nil {
		t.Fatalf("ReadPixels after green: %v", err)
	}
	if got := pixel(10, 10); got[1] < 80 || got[0] > 80 || got[2] > 80 {
		t.Fatalf("green pixel BGRA = %v, want green", got)
	}
	if got := pixel(80, 48); got[2] < 150 || got[1] > 90 || got[0] > 90 {
		t.Fatalf("preserved red pixel BGRA = %v, want red", got)
	}
}

func BenchmarkH264StreamDecoder(b *testing.B) {
	data, err := os.ReadFile("testdata/stream.h264")
	if err != nil {
		b.Fatal(err)
	}
	units := splitAccessUnits(data)
	dec, err := NewH264StreamDecoder(64, 64)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			b.Skipf("no H.264 stream decoder: %v", err)
		}
		b.Fatal(err)
	}
	defer dec.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		if _, _, err := dec.Decode(units[i%len(units)], Rect{Width: 64, Height: 64}); err != nil {
			b.Fatal(err)
		}
	}
}
