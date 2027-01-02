//go:build windows

package headless

import (
	"image"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/windows"
)

// renderer keeps one Direct3D offscreen renderer, recreated when the frame's
// size, scale or clear color changes.
type renderer struct {
	mode          platform.Renderer
	offscreen     *windows.Offscreen
	width, height int
	scale         float64
	clear         app.Color
	legacyUploads bool
}

// rendererAvailable says whether this build can draw screenshots.
// defaultScale is the screenshot scale when Options.Scale is zero.
// rendersTextEditor says whether screenshots show the text being edited, which the
// platform's native editor draws over the scene; the Windows and Linux renderers do not
// draw that overlay yet.
const rendersTextEditor = false

const defaultScale = 2

const rendererAvailable = true

func newRenderer(config app.Config) *renderer {
	return &renderer{mode: platform.Renderer(config.Renderer).Resolve(), legacyUploads: config.D3D11LegacyUploads}
}

func (r *renderer) close() {
	if r.offscreen != nil {
		r.offscreen.Close()
		r.offscreen = nil
	}
}

func (r *renderer) render(snapshot app.Snapshot, scale float64) (*image.RGBA, error) {
	if r.offscreen == nil || r.width != snapshot.Width || r.height != snapshot.Height || r.scale != scale || r.clear != snapshot.Clear {
		r.close()
		offscreen, err := windows.NewOffscreenWithConfig(platform.Config{
			Renderer: r.mode,
			Width:    snapshot.Width, Height: snapshot.Height,
			ClearColor:         platform.Color{Red: snapshot.Clear.Red, Green: snapshot.Clear.Green, Blue: snapshot.Clear.Blue, Alpha: snapshot.Clear.Alpha},
			D3D11LegacyUploads: r.legacyUploads,
		}, scale)
		if err != nil {
			return nil, err
		}
		r.offscreen, r.width, r.height, r.scale, r.clear = offscreen, snapshot.Width, snapshot.Height, scale, snapshot.Clear
	}
	rectangles, labels, _ := scenery(snapshot)
	if err := r.offscreen.Set(rectangles, labels); err != nil {
		return nil, err
	}
	picture, err := r.offscreen.Image()
	if err != nil {
		return nil, err
	}
	// The frame is opaque; the target is premultiplied.
	for index := 3; index < len(picture.Pix); index += 4 {
		picture.Pix[index] = 255
	}
	return picture, nil
}
