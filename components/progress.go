package components

import (
	"github.com/vivaui/viva/gfx"
)

// progressHeight is the thickness of a bar's track.
const progressHeight = 4

// ProgressTrackColor is the color of the unfilled part of a progress bar or ring. In a
// light theme the Muted fill is too close to white to show where the bar ends, so a
// little foreground is mixed in; a dark theme's Muted already reads.
func ProgressTrackColor(theme gfx.Theme) gfx.Color {
	if isDark(&theme) {
		return theme.Muted
	}
	return theme.Muted.Mix(theme.Foreground, 0.06)
}

// Progress paints the official bounded horizontal progress track and
// indicator. A non-finite or negative fraction is treated as zero.
//
// The indicator is a pill of its own, round at both ends at any width, laid on the
// left of the track.
func Progress(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, fraction float32) {
	if canvas == nil || bounds.Width <= 0 {
		return
	}
	if bounds.Height <= 0 {
		bounds.Height = progressHeight
	}
	if fraction != fraction || fraction < 0 {
		fraction = 0
	} else if fraction > 1 {
		fraction = 1
	}
	canvas.Rounded(bounds, bounds.Height/2, ProgressTrackColor(theme))
	if width := bounds.Width * fraction; width > 0 {
		canvas.Rounded(gfx.Rect{X: bounds.X, Y: bounds.Y, Width: width, Height: bounds.Height}, min(bounds.Height, width)/2, theme.Primary)
	}
}

// ProgressIndeterminate paints a track whose indicator is a segment sliding
// across it, for work of unknown length. phase is the caller's position in the
// cycle: 0 puts the segment off the left end, 1 off the right end. The caller
// schedules the frames; nothing here keeps time.
func ProgressIndeterminate(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, phase float32) {
	if canvas == nil || bounds.Width <= 0 {
		return
	}
	if bounds.Height <= 0 {
		bounds.Height = progressHeight
	}
	phase = min(max(phase, 0), 1)
	canvas.Rounded(bounds, bounds.Height/2, ProgressTrackColor(theme))
	segment := bounds.Width * 0.4
	start := -segment + (bounds.Width+segment)*phase
	paintProgressIndicator(canvas, theme, bounds, max(start, 0), min(start+segment, bounds.Width))
}

// paintProgressIndicator fills the track between two offsets from its left
// edge, by painting the full pill in the indicator color under a clip.
func paintProgressIndicator(canvas *gfx.Canvas, theme gfx.Theme, track gfx.Rect, from, to float32) {
	if to-from <= 0 {
		return
	}
	canvas.Clip(gfx.Rect{X: track.X + from, Y: track.Y, Width: to - from, Height: track.Height})
	canvas.Rounded(track, track.Height/2, theme.Primary)
	canvas.Unclip()
}

// ProgressRowHeight is the height of a labeled progress row: a text-sm line, the
// root's gap-3 and the track.
func ProgressRowHeight(theme gfx.Theme) float32 {
	return theme.Metrics.FontSizeM + 7 + theme.Metrics.GapItem*1.5 + progressHeight
}

// PaintProgressRow paints a ProgressLabel at the start and a ProgressValue at
// the end of a line, with the track on the line below, and returns the track's
// rectangle. bounds.Height is ignored; the row is ProgressRowHeight tall.
// value is the caller-formatted text, such as "64%".
func PaintProgressRow(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, label, value string, fraction float32) gfx.Rect {
	metrics := theme.Metrics
	line := metrics.FontSizeM + 7
	valueWidth := canvas.TextWidth(value, metrics.FontSizeM)
	canvas.Label(label, gfx.Rect{X: bounds.X, Y: bounds.Y, Width: max(bounds.Width-valueWidth-metrics.GapItem*1.5, 0), Height: line},
		gfx.TextStyle{Size: metrics.FontSizeM, Weight: gfx.WeightMedium, Color: theme.Foreground})
	canvas.LabelAligned(value, gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: line},
		gfx.TextStyle{Size: metrics.FontSizeM, Color: theme.MutedForeground}, gfx.AlignRight)
	track := gfx.Rect{X: bounds.X, Y: bounds.Y + line + metrics.GapItem*1.5, Width: bounds.Width, Height: progressHeight}
	Progress(canvas, theme, track, fraction)
	return track
}

// Status marks of a progress bar or ring, on a 24 unit grid with a round 2 unit stroke
// (the check) and a solid disc (the alert). Each is a literal so the linker keeps it as data.
var (
	progressCheckIcon = gfx.Icon{ViewBox: 24, Stroke: 2.5, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(4.5, 12.5), gfx.LineTo(9.5, 17.5), gfx.LineTo(19.5, 7),
	}}
	progressExclamationIcon = gfx.Icon{ViewBox: 24, Stroke: 2.5, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 3.5), gfx.LineTo(12, 14), gfx.MoveTo(12, 20), gfx.LineTo(12.01, 20),
	}}
)

// PaintProgressCheck draws the check that stands for a finished progress in color.
func PaintProgressCheck(canvas *gfx.Canvas, bounds gfx.Rect, color gfx.Color) {
	canvas.DrawIcon(progressCheckIcon, bounds, color)
}

// PaintProgressExclamation draws the exclamation mark that stands for a failed
// progress in color.
func PaintProgressExclamation(canvas *gfx.Canvas, bounds gfx.Rect, color gfx.Color) {
	canvas.DrawIcon(progressExclamationIcon, bounds, color)
}

// PaintProgressAlert draws a solid disc of color with the exclamation mark cut out of it,
// the mark beside the text of a failed bar.
func PaintProgressAlert(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, color gfx.Color) {
	canvas.Rounded(bounds, min(bounds.Width, bounds.Height)/2, color)
	inner := gfx.Rect{X: bounds.X + bounds.Width*0.2, Y: bounds.Y + bounds.Height*0.2, Width: bounds.Width * 0.6, Height: bounds.Height * 0.6}
	canvas.DrawIcon(progressExclamationIcon, inner, theme.Background)
}
