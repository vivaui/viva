package windows

import (
	"time"

	"github.com/vivaui/viva/internal/platform"
)

// The windows of the process rasterize their text with one DirectWrite/Direct2D
// rasterizer. Its scratch bitmaps grow to the largest label or batch of labels
// drawn so far, up to eight megabytes each, and its caches are keyed by font and
// text, not by window; a rasterizer per window paid for all of it again in every
// window. A label's pixels depend on its scale and its own colors, which every
// call is handed, and the results are read before the next call, so sharing it
// changes no pixel.
//
// Windows draw on the window thread, one at a time. The offscreen renderer can be
// used from any goroutine and keeps a rasterizer of its own.

var windowText struct {
	rasterizer *directRasterizer
	users      int       // window renderers that have drawn text
	lastUsed   time.Time // the last time a window rasterized text
}

// directRasterizer returns the rasterizer the renderer draws its text with,
// making it on first use.
func (renderer *renderer) directRasterizer() (*directRasterizer, error) {
	if renderer.window == 0 {
		if renderer.direct == nil {
			rasterizer, err := newDirectRasterizer()
			if err != nil {
				return nil, err
			}
			renderer.direct = rasterizer
		}
		return renderer.direct, nil
	}
	if !renderer.joinedText {
		renderer.joinedText = true
		windowText.users++
	}
	if windowText.rasterizer == nil {
		rasterizer, err := newDirectRasterizer()
		if err != nil {
			return nil, err
		}
		windowText.rasterizer = rasterizer
	}
	windowText.lastUsed = time.Now()
	return windowText.rasterizer, nil
}

// madeRasterizer is the renderer's rasterizer if one has been made, or nil.
func (renderer *renderer) madeRasterizer() *directRasterizer {
	if renderer.window == 0 {
		return renderer.direct
	}
	return windowText.rasterizer
}

// forgetRasterizer closes the rasterizer after the fonts or the text settings
// changed: the next label makes a new one. Every window hears of such a change,
// and the first to close the shared one closes it for all.
func (renderer *renderer) forgetRasterizer() {
	if renderer.window == 0 {
		if renderer.direct != nil {
			renderer.direct.close()
			renderer.direct = nil
		}
		return
	}
	if windowText.rasterizer != nil {
		windowText.rasterizer.close()
		windowText.rasterizer = nil
	}
}

// leaveRasterizer lets the renderer's rasterizer go as the renderer closes. The
// shared one is closed with the last window that drew text.
func (renderer *renderer) leaveRasterizer() {
	if renderer.direct != nil {
		renderer.direct.close()
		renderer.direct = nil
	}
	if !renderer.joinedText {
		return
	}
	renderer.joinedText = false
	if windowText.users--; windowText.users <= 0 {
		windowText.users = 0
		if windowText.rasterizer != nil {
			windowText.rasterizer.close()
			windowText.rasterizer = nil
		}
	}
}

// trimRasterizer gives back the rasterizer's scratch bitmaps once no window has
// drawn text for the idle delay; the next label makes them again at its own
// size. Its font and layout caches stay: they are bounded and cost a reshape.
func (renderer *renderer) trimRasterizer(now time.Time) {
	rasterizer := renderer.madeRasterizer()
	if rasterizer == nil {
		return
	}
	if renderer.window != 0 && now.Sub(windowText.lastUsed) < platform.IdleTrimDelay {
		return
	}
	rasterizer.releaseScratch()
}

// releaseScratch closes the bitmaps the rasterizer draws into and the pixels it
// copies out of them. They are made again on the next draw.
func (rasterizer *directRasterizer) releaseScratch() {
	for _, target := range [...]*directTarget{rasterizer.opaque, rasterizer.translucent, rasterizer.batchOpaque, rasterizer.batchTranslucent} {
		if target != nil {
			target.releaseScratch()
		}
	}
	if rasterizer.gdi != nil && rasterizer.gdi.bitmap != nil {
		rasterizer.gdi.bitmap.close()
		rasterizer.gdi.bitmap = nil
	}
	rasterizer.output = nil
}

// releaseScratch closes the target's bitmap; bind makes one of the size it is
// asked for, not of the largest it had.
func (target *directTarget) releaseScratch() {
	if target.scratch != nil {
		target.scratch.close()
		target.scratch = nil
	}
	target.width, target.height = 0, 0
}
