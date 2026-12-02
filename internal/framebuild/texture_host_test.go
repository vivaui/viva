package framebuild

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestHostAndMediaNativeTextureToggle(t *testing.T) {
	t.Cleanup(func() {
		platform.SetHostNativeTextures(false)
		platform.SetMediaNativeTextures(false)
	})

	build := func() int {
		var canvas gfx.Canvas
		texture := gfx.NativeTexture{ID: 7, Handle: 0x55, Width: 32, Height: 16, Version: 1}
		canvas.DrawTexture(&texture, gfx.Rect{X: 0, Y: 0, Width: 32, Height: 16}, 0)
		frame, err := New(&canvas).Build()
		if err != nil {
			t.Fatal(err)
		}
		return len(frame.TextLabels)
	}

	if !platform.NativeTextures {
		if got := build(); got != 0 {
			t.Fatalf("with native textures disabled, got %d labels, want 0", got)
		}
	}

	platform.SetHostNativeTextures(true)
	if got := build(); got != 1 {
		t.Fatalf("with host native textures enabled, got %d labels, want 1", got)
	}
	platform.SetHostNativeTextures(false)

	platform.SetMediaNativeTextures(true)
	if got := build(); got != 1 {
		t.Fatalf("with media native textures enabled, got %d labels, want 1", got)
	}
	platform.SetMediaNativeTextures(false)

	if !platform.NativeTextures {
		if got := build(); got != 0 {
			t.Fatalf("after disabling native textures, got %d labels, want 0", got)
		}
	}
}
