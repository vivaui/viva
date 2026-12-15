package video

import (
	"errors"
	"os"
	"testing"
)

func TestNewH264DecoderValidatesSurface(t *testing.T) {
	for _, size := range [][2]int{{0, 16}, {16, 0}, {-1, 16}} {
		if _, err := NewH264Decoder(size[0], size[1]); err == nil {
			t.Fatalf("NewH264Decoder(%d, %d) succeeded", size[0], size[1])
		}
	}
}

func TestH264DecoderDecodeAndReadPixels(t *testing.T) {
	dec, err := NewH264Decoder(64, 64)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			t.Skipf("no GPU H.264 decoder: %v", err)
		}
		t.Fatal(err)
	}
	data, err := os.ReadFile("../internal/media/testdata/stream.h264")
	if err != nil {
		dec.Close()
		t.Fatal(err)
	}
	units := splitAccessUnits(data)
	decoded := 0
	var frame Frame
	for i, unit := range units[:4] {
		f, ok, err := dec.Decode(unit, Rect{Width: 64, Height: 64})
		if err != nil {
			t.Fatalf("unit %d: %v", i, err)
		}
		if ok {
			decoded++
			frame = f
		}
	}
	if decoded == 0 {
		t.Fatal("no picture decoded")
	}
	if frame.Texture.ID == 0 || frame.Texture.Handle == 0 || frame.Texture.Width != 64 || frame.Texture.Height != 64 {
		t.Fatalf("texture = %+v", frame.Texture)
	}
	if frame.Texture.Version == 0 {
		t.Fatal("texture version is zero")
	}
	if frame.Updated != (Rect{Width: 64, Height: 64}) {
		t.Fatalf("updated = %+v, want 64x64 at 0,0", frame.Updated)
	}
	pixels := make([]byte, 4*4*4)
	if err := dec.ReadPixels(pixels, Rect{X: 10, Y: 10, Width: 4, Height: 4}); err != nil {
		t.Fatalf("ReadPixels: %v", err)
	}
	if pixels[2] < 180 || pixels[1] > 80 || pixels[0] > 80 {
		t.Fatalf("red pixel BGRA = %v, want red", pixels[:4])
	}
	if err := dec.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := dec.Decode(units[0], Rect{Width: 64, Height: 64}); ok || err != nil {
		t.Fatalf("Decode after Close = ok %v, err %v, want false nil", ok, err)
	}
	if err := dec.ReadPixels(pixels, Rect{X: 10, Y: 10, Width: 4, Height: 4}); err == nil {
		t.Fatal("ReadPixels after Close succeeded")
	}
}

// splitAccessUnits splits an Annex B stream at AUD NAL units.
func splitAccessUnits(data []byte) [][]byte {
	type nal struct {
		start int
		typ   byte
	}
	var nals []nal
	for i := 0; i+3 < len(data); {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			start := i
			if i > 0 && data[i-1] == 0 {
				start = i - 1
			}
			nals = append(nals, nal{start: start, typ: data[i+3] & 0x1f})
			i += 3
			continue
		}
		i++
	}
	var units [][]byte
	for i := range nals {
		end := len(data)
		if i+1 < len(nals) {
			end = nals[i+1].start
		}
		if nals[i].typ == 9 {
			units = append(units, nil)
		}
		if len(units) > 0 {
			u := &units[len(units)-1]
			*u = append(*u, data[nals[i].start:end]...)
		}
	}
	return units
}
