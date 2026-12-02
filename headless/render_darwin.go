//go:build !viva_host && darwin && vivahead && !ios

package headless

import (
	"errors"
	"image"
	"os"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/darwin"
	"github.com/vivaui/viva/internal/render"
)

// offscreen is what draws a frame to pixels: the Metal pipelines, or the CPU
// rasterizer on a machine with no Metal device.
type offscreen interface {
	Set([]render.Rectangle, []platform.TextLabel, *platform.TextInput) error
	Render() ([]byte, int, int, error)
	Close()
}

// softwareRenderingRequested says the caller asked for the CPU renderer even
// where a GPU exists, as VIVA_SOFTWARE_RENDERING=1 asks of a window.
func softwareRenderingRequested() bool { return os.Getenv("VIVA_SOFTWARE_RENDERING") == "1" }

// renderer keeps one Metal offscreen renderer, recreated when the frame's
// size, scale or clear color changes.
type renderer struct {
	offscreen     offscreen
	width, height int
	scale         float64
	clear         app.Color
}

// rendererAvailable says whether this build can draw screenshots.
// defaultScale is the screenshot scale when Options.Scale is zero.
// rendersTextEditor says whether screenshots show the text being edited, which the
// platform's native editor draws over the scene; the Windows and Linux renderers do not
// draw that overlay yet.
const rendersTextEditor = true

const defaultScale = 2

const rendererAvailable = true

func newRenderer(app.Config) *renderer { return &renderer{} }

func (r *renderer) close() {
	if r.offscreen != nil {
		r.offscreen.Close()
		r.offscreen = nil
	}
}

func (r *renderer) render(snapshot app.Snapshot, scale float64) (*image.RGBA, error) {
	if r.offscreen == nil || r.width != snapshot.Width || r.height != snapshot.Height || r.scale != scale || r.clear != snapshot.Clear {
		r.close()
		clear := platform.Color{Red: snapshot.Clear.Red, Green: snapshot.Clear.Green, Blue: snapshot.Clear.Blue, Alpha: snapshot.Clear.Alpha}
		var target offscreen
		if !softwareRenderingRequested() {
			gpu, err := darwin.NewOffscreen(snapshot.Width, snapshot.Height, scale, clear)
			switch {
			case err == nil:
				target = gpu
			case errors.Is(err, platform.ErrNoGraphics):
				// No Metal device: the CPU renderer draws the screenshot.
			default:
				return nil, err
			}
		}
		if target == nil {
			cpu, err := darwin.NewCPUOffscreen(snapshot.Width, snapshot.Height, scale, clear)
			if err != nil {
				return nil, err
			}
			target = cpu
		}
		offscreen := target
		r.offscreen, r.width, r.height, r.scale, r.clear = offscreen, snapshot.Width, snapshot.Height, scale, snapshot.Clear
	}
	rectangles, labels, input := scenery(snapshot)
	if err := r.offscreen.Set(rectangles, labels, input); err != nil {
		return nil, err
	}
	pixels, width, height, err := r.offscreen.Render()
	if err != nil {
		return nil, err
	}
	// Metal wrote premultiplied BGRA, including the window's transparency.
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for index := 0; index+3 < len(pixels); index += 4 {
		picture.Pix[index], picture.Pix[index+1], picture.Pix[index+2], picture.Pix[index+3] =
			pixels[index+2], pixels[index+1], pixels[index], pixels[index+3]
	}
	return picture, nil
}
