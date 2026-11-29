//go:build darwin && vivahead && !ios

package darwin

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/media"
	"github.com/vivaui/viva/internal/platform"
)

func TestOffscreenDrawsSharedVideoTexture(t *testing.T) {
	offscreen, err := NewOffscreen(160, 90, 1, Color{Alpha: 1})
	if err != nil {
		t.Skipf("no Metal device: %v", err)
	}
	defer offscreen.Close()

	abs, err := filepath.Abs("../../media/testdata/colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := media.Open(media.Source{Path: abs})
	if err != nil {
		t.Fatalf("media.Open: %v", err)
	}
	defer engine.Close()

	waitFrame := func(wantChanged bool) media.Picture {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			pic, changed, ok := engine.Frame()
			if ok && (!wantChanged || changed) {
				return pic
			}
			time.Sleep(20 * time.Millisecond)
		}
		state, serr := engine.State()
		t.Fatalf("no video frame in 5s (state=%v err=%v)", state, serr)
		return media.Picture{}
	}

	pic1 := waitFrame(true)
	label := platform.TextLabel{
		X: 0, Y: 0, Width: 160, Height: 90,
		TextureID: pic1.ID, TextureHandle: pic1.Handle,
		TextureWidth: pic1.W, TextureHeight: pic1.H, TextureVersion: 1,
	}
	if err := offscreen.Set(nil, []platform.TextLabel{label}, nil); err != nil {
		t.Fatalf("offscreen.Set frame 1: %v", err)
	}
	pixels, width, _, err := offscreen.Render()
	if err != nil {
		t.Fatalf("offscreen.Render frame 1: %v", err)
	}
	if b, g, r, a := pixelAt(pixels, width, 80, 45); r < 180 || a < 240 {
		t.Fatalf("frame 1 (t=0) pixel = BGRA(%d,%d,%d,%d), want red-ish opaque", b, g, r, a)
	}

	// Clipping (Cover mode) scissors the shared texture outside its clip rect.
	clipped := label
	clipped.Clipped = true
	clipped.Clip = gfx.Rect{X: 0, Y: 0, Width: 40, Height: 40}
	if err := offscreen.Set(nil, []platform.TextLabel{clipped}, nil); err != nil {
		t.Fatalf("offscreen.Set clipped: %v", err)
	}
	pixelsC, widthC, _, err := offscreen.Render()
	if err != nil {
		t.Fatalf("offscreen.Render clipped: %v", err)
	}
	if b, g, r, a := pixelAt(pixelsC, widthC, 20, 20); r < 180 || a < 240 {
		t.Fatalf("inside clip = BGRA(%d,%d,%d,%d), want red-ish opaque", b, g, r, a)
	}
	if b, g, r, a := pixelAt(pixelsC, widthC, 100, 60); r > 10 || g > 10 || b > 10 {
		t.Fatalf("outside clip = BGRA(%d,%d,%d,%d), want clear color", b, g, r, a)
	}

	// Seeking to 2.5s updates the IOSurface in place on the reused VivaTextLayer.
	engine.Seek(2500 * time.Millisecond)
	pic2 := waitFrame(true)
	if pic2.ID != pic1.ID {
		t.Fatalf("texture ID changed across frames: %d -> %d", pic1.ID, pic2.ID)
	}
	label2 := platform.TextLabel{
		X: 0, Y: 0, Width: 160, Height: 90,
		TextureID: pic2.ID, TextureHandle: pic2.Handle,
		TextureWidth: pic2.W, TextureHeight: pic2.H, TextureVersion: 2,
	}
	if err := offscreen.Set(nil, []platform.TextLabel{label2}, nil); err != nil {
		t.Fatalf("offscreen.Set frame 2: %v", err)
	}
	pixels2, width2, _, err := offscreen.Render()
	if err != nil {
		t.Fatalf("offscreen.Render frame 2: %v", err)
	}
	if b, g, r, a := pixelAt(pixels2, width2, 80, 45); b < 180 || r > 100 || a < 240 {
		t.Fatalf("frame 2 (t=2.5s) pixel = BGRA(%d,%d,%d,%d), want blue-ish opaque", b, g, r, a)
	}

	// Closing the media engine must leave the renderer's retained IOSurface valid.
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
	pixels3, width3, _, err := offscreen.Render()
	if err != nil {
		t.Fatalf("offscreen.Render after engine.Close: %v", err)
	}
	if b, g, r, a := pixelAt(pixels3, width3, 80, 45); b < 180 || r > 100 || a < 240 {
		t.Fatalf("after engine.Close pixel = BGRA(%d,%d,%d,%d), want blue-ish opaque", b, g, r, a)
	}
}
