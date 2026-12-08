package components

import (
	"sync"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

// SpinnerPhase selects one of the eight static frames in the sixteen-pixel
// loading indicator. Advancing the phase and scheduling another frame are
// explicit caller responsibilities.
type SpinnerPhase = base.SpinnerPhase

const (
	spinnerPhaseCount SpinnerPhase = 8
	spinnerSize                    = float32(16)
	spinnerSpokeInner              = float32(4)
	spinnerSpokeOuter              = float32(7)
	spinnerSpokeWidth              = float32(2)

	// SpinnerLabel is the official accessible name for the status indicator.
	SpinnerLabel = "Loading"
)

// spinnerSpokes holds one immutable radial stroke per direction, clockwise
// from twelve o'clock. The stroke's centerline stops one radius inside the
// icon, leaving a round cap at either end. Sharing the geometry keeps painting
// allocation-free and gives diagonal spokes the same smooth caps as the rest.
// gfx.Path has no literal form, so the spokes are built by the first spinner
// that paints instead of by a package initializer every importing program would
// run.
var (
	spinnerSpokes     [8]gfx.Path
	spinnerSpokesOnce sync.Once
)

func spinnerSpokePaths() *[8]gfx.Path {
	spinnerSpokesOnce.Do(func() {
		const diagonal = float32(0.7071067811865476)
		directions := [8][2]float32{
			{0, -1}, {diagonal, -diagonal}, {1, 0}, {diagonal, diagonal},
			{0, 1}, {-diagonal, diagonal}, {-1, 0}, {-diagonal, -diagonal},
		}
		for index, direction := range directions {
			center := spinnerSize / 2
			spinnerSpokes[index] = gfx.NewPath(spinnerSize, spinnerSize,
				gfx.MoveTo(center+direction[0]*spinnerSpokeInner, center+direction[1]*spinnerSpokeInner),
				gfx.LineTo(center+direction[0]*spinnerSpokeOuter, center+direction[1]*spinnerSpokeOuter),
			)
		}
	})
	return &spinnerSpokes
}

// SpinnerLayout reports the fitted icon geometry and semantic label.
type SpinnerLayout struct {
	Bounds gfx.Rect
	Phase  SpinnerPhase
	Label  string
}

// PaintSpinner paints one caller-selected static frame of the sixteen-pixel
// loading indicator. The brightest spoke is the phase and the fade trails behind
// it, so advancing the phase turns the indicator clockwise. It never starts a
// timer, schedules a frame, or retains phase.
func PaintSpinner(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, phase SpinnerPhase) SpinnerLayout {
	if canvas == nil || bounds.Width <= 0 || bounds.Height <= 0 {
		return SpinnerLayout{}
	}
	size := min(bounds.Width, bounds.Height, spinnerSize)
	icon := gfx.Rect{
		X:      bounds.X + (bounds.Width-size)/2,
		Y:      bounds.Y + (bounds.Height-size)/2,
		Width:  size,
		Height: size,
	}
	phase %= spinnerPhaseCount
	spokes := spinnerSpokePaths()
	for index, spoke := range spokes {
		distance := (int(phase) - index + len(spokes)) % len(spokes)
		color := theme.Foreground
		color.Alpha *= 1 - float32(distance)*0.10
		canvas.DrawPath(spoke, icon, gfx.PathStyle{
			Stroke: color, StrokeWidth: spinnerSpokeWidth * size / spinnerSize, Cap: gfx.CapRound,
		})
	}
	return SpinnerLayout{Bounds: icon, Phase: phase, Label: SpinnerLabel}
}
