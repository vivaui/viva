package ui

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

func paintProgress(f *Frame, n *Node) {
	r := n.Rect
	palette := f.Palette
	switch n.Status {
	case StatusSuccess:
		palette.Primary = palette.Success
	case StatusWarning:
		palette.Primary = palette.WarningColor()
	case StatusDanger:
		palette.Primary = palette.Danger
	}
	if n.Circle {
		if n.Pie {
			paintProgressPie(f, n, palette)
		} else {
			paintProgressRing(f, n, palette)
		}
		return
	}
	if n.Segments > 1 && n.Natural >= 0 {
		paintProgressSegments(f, n, palette)
		return
	}
	canvas := f.Surface
	if r.Width <= 0 {
		return
	}
	track := r
	if n.Text != "" {
		track = paintProgressBarValue(f, n, palette)
	}
	if track.Width <= 0 {
		return
	}
	if track.Height <= 0 || track.Height > ProgressHeight && n.Text != "" {
		track.Height = ProgressHeight
	}
	if n.Text != "" {
		track.Y = r.Y + (r.Height-track.Height)/2
	}
	if n.Natural >= 0 {
		components.Progress(canvas, palette, track, n.Natural)
		paintProgressHit(f, n, r, n.Natural)
		return
	}
	canvas.Rounded(track, track.Height/2, components.ProgressTrackColor(palette))
	segment := track.Width * IndeterminateShare
	x := track.X + (track.Width-segment)/2
	if !canvas.ReduceMotion() {
		phase := float32(canvas.Now()%IndeterminatePeriod) / float32(IndeterminatePeriod)
		x = track.X - segment + phase*(track.Width+segment)
		if f.Visible(n) {
			canvas.RequestFrame()
		}
	}
	canvas.Clip(track)
	canvas.Rounded(Rect{X: x, Y: track.Y, Width: segment, Height: track.Height}, track.Height/2, palette.Primary)
	canvas.Unclip()
	paintProgressHit(f, n, r, -1)
}

// The measures of the text at the end of a bar: a line of text above the track's
// thickness, the gap before it, and the narrowest it is, so that a column of bars
// with different figures keeps its tracks the same length.
const (
	progressTextGap      = 16
	progressTextMinWidth = 32
	progressIconGap      = 4
	progressIconSize     = 12
)

// progressBarText sizes the text a bar shows at its end: the font, and the width the text
// and, for a danger status, its alert icon take.
func progressBarText(f *Frame, n *Node) (size, width float32) {
	size = f.Palette.Metrics.FontSizeS
	width = f.Surface.TextWidth(n.Text, size)
	if n.Status == StatusDanger {
		width += progressIconGap + progressIconSize
	}
	return size, max(width, progressTextMinWidth)
}

// paintProgressBarValue paints the text of a bar at its end, right aligned, with the alert
// icon after it for a danger status, and returns the track left of it.
func paintProgressBarValue(f *Frame, n *Node, palette Theme) Rect {
	canvas := f.Surface
	r := n.Rect
	size, width := progressBarText(f, n)
	block := Rect{X: r.X + r.Width - width, Y: r.Y, Width: width, Height: r.Height}
	textBlock := block
	if n.Status == StatusDanger {
		icon := Rect{X: block.X + block.Width - progressIconSize, Y: r.Y + (r.Height-progressIconSize)/2, Width: progressIconSize, Height: progressIconSize}
		components.PaintProgressAlert(canvas, palette, icon, palette.Danger)
		textBlock.Width -= progressIconSize + progressIconGap
	}
	canvas.LabelAligned(n.Text, textBlock, gfx.TextStyle{Size: size, Color: palette.MutedForeground}, gfx.AlignRight)
	return Rect{X: r.X, Y: r.Y, Width: max(r.Width-width-progressTextGap, 0), Height: ProgressHeight}
}

// paintProgressHit declares the accessible progress bar: a read-only range for a
// determinate bar, no number while it is indeterminate, and never a keyboard stop
// or a press target. A bar is exposed when it is named: Label is what assistive
// technology announces, and an unnamed bar would be an empty node that also took
// the pointer from whatever holds it.
func paintProgressHit(f *Frame, n *Node, r Rect, fraction float32) {
	if n.ID.IsZero() || n.Label == "" {
		return
	}
	options := gfx.HitOptions{Role: gfx.RoleProgressBar, SkipFocus: true, Range: gfx.ValueRange{Min: 0, Max: 100}}
	if fraction >= 0 {
		options.Range.Set = true
		options.Range.Now = float64(min(max(fraction, 0), 1)) * 100
	}
	f.Surface.HitWithOptions(n.ID, r, n.Label, options)
}

func paintSpinner(f *Frame, n *Node) {
	canvas := f.Surface
	phase := components.SpinnerPhase(0)
	if !canvas.ReduceMotion() && canvas.WindowActive() {
		phase = components.SpinnerPhase(canvas.Now() / SpinnerStep % 8)
		if f.Visible(n) {
			canvas.RequestFrameIn(SpinnerStep)
		}
	}
	components.PaintSpinner(canvas, f.Palette, n.Rect, phase)
}

// progressRingStroke is the thickness of a ring of the given side: the sizes of a ring
// that has a figure in it (about 48, 64 and 80 across) take three, four and eight, and
// a ring too small to hold a figure is a quarter of its side thick.
func progressRingStroke(side float32) float32 {
	switch {
	case side <= progressMiniSide:
		return side / 4
	case side <= 48:
		return 3
	case side < 80:
		return 4
	}
	return 8
}

// progressMiniSide is the side up to which a ring or pie is a mark in a line of text:
// no figure, and a track that is a pale tint of the fill rather than gray.
const progressMiniSide = 24

// progressRingBox is the square a ring or pie is drawn in: as large as the smaller side of
// the element, centered in it.
func progressRingBox(r Rect) (Rect, float32) {
	side := min(r.Width, r.Height)
	return Rect{X: r.X + (r.Width-side)/2, Y: r.Y + (r.Height-side)/2, Width: side, Height: side}, side
}

// progressTint is color as a pale track: the fill's own hue at a fraction of its strength.
func progressTint(color Color) Color {
	color.Alpha *= 0.35
	return color
}

// paintProgressRing draws a circular Progress: a track ring and over it the arc of the
// fraction, clockwise from twelve o'clock. A ring with room for it shows the figure in its
// middle, a check for success or an exclamation mark for danger. An indeterminate one is
// an arc of a quarter turn that keeps going round, and holds still when the system asks
// for reduced motion.
func paintProgressRing(f *Frame, n *Node, palette Theme) {
	canvas := f.Surface
	box, side := progressRingBox(n.Rect)
	if side <= 0 {
		return
	}
	width := progressRingStroke(side)
	radius := (side - width) / 2
	mini := side <= progressMiniSide
	track, trackWidth := components.ProgressTrackColor(palette), max(2, width-2)
	if mini {
		track, trackWidth = progressTint(palette.Primary), width
	}
	builder := canvas.PathBuilder()
	builder.Arc(side/2, side/2, radius, -90, 360)
	canvas.DrawPath(builder.Path(side, side), box, gfx.PathStyle{Stroke: track, StrokeWidth: trackWidth})
	filled := min(n.Natural, 1)
	start, sweep, fraction := float32(-90), filled*360, filled
	if n.Natural < 0 {
		sweep, fraction = 90, -1
		if !canvas.ReduceMotion() {
			start += 360 * float32(canvas.Now()%IndeterminatePeriod) / float32(IndeterminatePeriod)
			if f.Visible(n) {
				canvas.RequestFrame()
			}
		}
	}
	if sweep > 0 {
		builder = canvas.PathBuilder()
		builder.Arc(side/2, side/2, radius, start, min(sweep, 359.9))
		canvas.DrawPath(builder.Path(side, side), box, gfx.PathStyle{Stroke: palette.Primary, StrokeWidth: width})
	}
	if n.Text != "" && !mini {
		paintProgressRingValue(f, n, palette, box, side)
	}
	paintProgressHit(f, n, box, fraction)
}

// paintProgressRingValue puts the figure in the middle of a ring: a check for success, an
// exclamation mark for danger, else the text.
func paintProgressRingValue(f *Frame, n *Node, palette Theme, box Rect, side float32) {
	canvas := f.Surface
	metrics := palette.Metrics
	size := metrics.FontSizeM
	icon := float32(16)
	switch {
	case side <= 48:
		size, icon = metrics.FontSizeS, 14
	case side >= 80:
		size = metrics.FontSizeL * 0.9
	}
	middle := Rect{X: box.X + (box.Width-icon)/2, Y: box.Y + (box.Height-icon)/2, Width: icon, Height: icon}
	switch n.Status {
	case StatusSuccess:
		components.PaintProgressCheck(canvas, middle, palette.Primary)
	case StatusDanger:
		components.PaintProgressExclamation(canvas, middle, palette.Primary)
	default:
		canvas.LabelCenter(n.Text, box, gfx.TextStyle{Size: size, Color: palette.MutedForeground})
	}
}

// paintProgressPie draws a Progress as a disc: a pale tint of the fill with the sector of the
// fraction over it in the fill, clockwise from twelve o'clock. A success is the check alone.
func paintProgressPie(f *Frame, n *Node, palette Theme) {
	canvas := f.Surface
	box, side := progressRingBox(n.Rect)
	if side <= 0 {
		return
	}
	fraction := min(max(n.Natural, 0), 1)
	if n.Status == StatusSuccess {
		components.PaintProgressCheck(canvas, Rect{X: box.X - 1, Y: box.Y - 1, Width: side + 2, Height: side + 2}, palette.Primary)
		paintProgressHit(f, n, box, fraction)
		return
	}
	canvas.Rounded(box, side/2, progressTint(palette.Primary))
	if fraction > 0 {
		builder := canvas.PathBuilder()
		builder.Arc(side/2, side/2, side/2, -90, min(fraction*360, 359.9))
		builder.LineTo(side/2, side/2)
		builder.Close()
		canvas.DrawPath(builder.Path(side, side), box, gfx.PathStyle{Fill: palette.Primary})
	}
	paintProgressHit(f, n, box, fraction)
}

// paintProgressSegments draws a Progress as separate segments: the first of them
// filled, a segment from half of it.
func paintProgressSegments(f *Frame, n *Node, palette Theme) {
	canvas := f.Surface
	r := n.Rect
	if r.Height <= 0 {
		r.Height = ProgressHeight
	}
	count := int(n.Segments)
	const gap = float32(3)
	width := (r.Width - gap*float32(count-1)) / float32(count)
	if width <= 0 {
		return
	}
	filled := int(min(n.Natural, 1)*float32(count) + 0.5)
	for i := range count {
		color := components.ProgressTrackColor(palette)
		if i < filled {
			color = palette.Primary
		}
		canvas.Rounded(Rect{X: r.X + float32(i)*(width+gap), Y: r.Y, Width: width, Height: r.Height}, r.Height/2, color)
	}
	paintProgressHit(f, n, r, min(n.Natural, 1))
}
