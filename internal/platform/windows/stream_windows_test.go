//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"os"
	"testing"

	"github.com/vivaui/viva/internal/media"
	"github.com/vivaui/viva/internal/platform"
)

func splitStreamAccessUnits(data []byte) [][]byte {
	type nal struct {
		start, end int
		typ        byte
	}
	var nals []nal
	for i := 0; i+3 <= len(data); {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			start := i
			if i > 0 && data[i-1] == 0 {
				start = i - 1
			}
			off := i + 3
			if off >= len(data) {
				break
			}
			nals = append(nals, nal{start: start, typ: data[off] & 0x1f})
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
			units = append(units, nil)
		}
		if len(units) > 0 {
			u := &units[len(units)-1]
			*u = append(*u, data[nals[i].start:nals[i].end]...)
		}
	}
	return units
}

func channel(p interface{ RGBA() (r, g, b, a uint32) }) (r, g, b, a uint8) {
	rr, gg, bb, aa := p.RGBA()
	return uint8(rr >> 8), uint8(gg >> 8), uint8(bb >> 8), uint8(aa >> 8)
}

func TestStreamDecoderDrawsSharedSurface(t *testing.T) {
	offscreen, err := NewOffscreen(128, 128, 1, platform.Color{})
	if err != nil {
		t.Skipf("offscreen renderer unavailable: %v", err)
	}
	defer offscreen.Close()
	data, err := os.ReadFile("../../media/testdata/stream.h264")
	if err != nil {
		t.Fatal(err)
	}
	units := splitStreamAccessUnits(data)
	if len(units) < 8 {
		t.Fatalf("fixture has %d access units", len(units))
	}
	dec, err := media.NewH264StreamDecoder(128, 128)
	if err != nil {
		if errors.Is(err, media.ErrUnsupported) {
			t.Skipf("no stream decoder: %v", err)
		}
		t.Fatalf("NewH264StreamDecoder: %v", err)
	}
	defer dec.Close()
	var last media.StreamPicture
	version := uint32(0)
	draw := func(p media.StreamPicture) {
		version++
		label := platform.TextLabel{
			Width: 128, Height: 128,
			TextureID: p.ID, TextureHandle: p.Handle,
			TextureWidth: p.W, TextureHeight: p.H, TextureVersion: version,
		}
		if err := offscreen.Set(nil, []platform.TextLabel{label}); err != nil {
			t.Fatal(err)
		}
	}
	// Four red frames drawn into a 64x64 rectangle at (32, 32).
	for i := 0; i < 4; i++ {
		p, ok, err := dec.Decode(units[i], media.Rect{X: 32, Y: 32, Width: 64, Height: 64})
		if err != nil {
			t.Fatalf("red frame %d: %v", i, err)
		}
		if ok {
			last = p
			if p.Updated != (media.Rect{X: 32, Y: 32, Width: 64, Height: 64}) {
				t.Fatalf("red updated = %+v, want 64x64 at 32,32", p.Updated)
			}
		}
	}
	if last.Handle == 0 {
		t.Fatal("no red picture")
	}
	draw(last)
	redImage, err := offscreen.Image()
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := channel(redImage.At(48, 48)); r < 180 || g > 80 || b > 80 {
		t.Fatalf("red rectangle pixel = (%d,%d,%d), want red", r, g, b)
	}
	if r, g, b, _ := channel(redImage.At(16, 16)); r > 40 || g > 40 || b > 40 {
		t.Fatalf("outside rectangle pixel = (%d,%d,%d), want black", r, g, b)
	}
	// Four green frames drawn at (0, 0), 64x64: the partial update keeps red
	// where the new picture does not reach.
	for i := 4; i < 8; i++ {
		p, ok, err := dec.Decode(units[i], media.Rect{X: 0, Y: 0, Width: 128, Height: 128})
		if err != nil {
			t.Fatalf("green frame %d: %v", i, err)
		}
		if ok {
			last = p
			if p.Updated != (media.Rect{Width: 64, Height: 64}) {
				t.Fatalf("green updated = %+v, want 64x64 at 0,0", p.Updated)
			}
		}
	}
	draw(last)
	greenImage, err := offscreen.Image()
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := channel(greenImage.At(10, 10)); g < 80 || r > 80 || b > 80 {
		t.Fatalf("green rectangle pixel = (%d,%d,%d), want green", r, g, b)
	}
	if r, g, b, _ := channel(greenImage.At(80, 48)); r < 150 || g > 90 || b > 90 {
		t.Fatalf("preserved red pixel = (%d,%d,%d), want red", r, g, b)
	}
	if r, g, b, _ := channel(greenImage.At(110, 110)); r > 40 || g > 40 || b > 40 {
		t.Fatalf("outside partial update pixel = (%d,%d,%d), want black", r, g, b)
	}
}
