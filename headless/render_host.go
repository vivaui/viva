//go:build viva_host

package headless

import (
	"image"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/host"
)

const (
	rendererAvailable = true
	defaultScale      = 2
	rendersTextEditor = true
)

type renderer struct {
	target host.Offscreen
	config host.OffscreenConfig
}

func newRenderer(app.Config) *renderer { return &renderer{} }

func (r *renderer) close() {
	if r.target != nil {
		r.target.Close()
		r.target = nil
	}
}

func (r *renderer) render(s app.Snapshot, scale float64) (*image.RGBA, error) {
	c := host.OffscreenConfig{Width: s.Width, Height: s.Height, Scale: scale,
		ClearColor: host.Color{Red: s.Clear.Red, Green: s.Clear.Green, Blue: s.Clear.Blue, Alpha: s.Clear.Alpha}}
	if r.target == nil || r.config != c {
		r.close()
		var err error
		r.target, err = host.NewOffscreen(c)
		if err != nil {
			return nil, err
		}
		r.config = c
	}
	rectangles, labels, input := scenery(s)
	if err := r.target.Set(host.Frame{Rectangles: rectangles, TextLabels: labels,
		TextInput: host.TextInputUpdate{Changed: true, Input: input}}); err != nil {
		return nil, err
	}
	return r.target.Image()
}
