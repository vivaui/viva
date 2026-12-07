// Package rate is the opt-in page control for a star rating: a row of stars
// that shows a score and, unless it is read only, lets the user choose one. A
// page keeps a Rate in its model beside the score it edits:
//
//	m.rate = rate.New().AllowHalf()
//	// in the page:
//	m.rate.View(c, "Rating", &m.score)
//	if m.rate.Changed() {
//		// the user chose a new score; m.score already holds it
//	}
//
// The score is a number of stars from zero to Count, a whole number or, with
// AllowHalf, a multiple of one half. A click on a star chooses it, on the left
// half of a star chooses the half with AllowHalf, and a click on the score
// already chosen clears it unless KeepScore is set. While the pointer is over
// the stars they show the score a click would choose.
//
// The stars are one tab stop. The arrow keys change the score by one star, or
// one half with AllowHalf, and Home and End choose none and all of the stars. A
// ReadOnly rating shows the score and takes no input.
//
// It is a separate package so an application that does not import it pays
// nothing for it. Keep a Rate in the model: its handlers and draw function are
// made once, so a warm paint allocates nothing. Do not copy a Rate after it has
// been declared.
package rate

import (
	"math"
	"strconv"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

// DefaultColor is the color of a chosen star unless Color gives another: Arco Design's gold-6. While
// the pointer previews a score, the stars up to it take the lighter hoverColor, gold-5.
var (
	DefaultColor = gfx.RGB(247, 186, 30)
	hoverColor   = gfx.RGB(249, 204, 69)
)

// starPoints is a five pointed star in a 24 unit box; drawn filled and stroked in one color with
// round joins, its points come out rounded.
var starPoints = [10][2]float32{
	{12, 3.2}, {14.6, 9.0}, {20.9, 9.6}, {16.1, 13.8}, {17.6, 20.0},
	{12, 16.8}, {6.4, 20.0}, {7.9, 13.8}, {3.1, 9.6}, {9.4, 9.0},
}

// drawStar paints one star in bounds, in color, with rounded points.
func drawStar(canvas *gfx.Canvas, bounds gfx.Rect, color gfx.Color) {
	builder := canvas.PathBuilder()
	for i, point := range starPoints {
		if i == 0 {
			builder.MoveTo(point[0], point[1])
		} else {
			builder.LineTo(point[0], point[1])
		}
	}
	builder.Close()
	canvas.DrawPath(builder.Path(24, 24), bounds, gfx.PathStyle{Fill: color, Stroke: color, StrokeWidth: 2.2, Join: gfx.JoinRound})
}

// swellSlot is the slot of a star's swell among those of its part; a star under the pointer grows
// to swellScale and settles when the pointer leaves, over 0.2 s.
const (
	swellSlot  = 15
	swellScale = 1.2
)

var swellMotion = gfx.Motion{Duration: 200 * time.Millisecond, Easing: gfx.EaseSettle}

// names are the accessible names of the stars, made once.
var names [16]string

func init() {
	for i := range names {
		names[i] = strconv.Itoa(i + 1)
	}
}

func name(i int) string {
	if i < len(names) {
		return names[i]
	}
	return strconv.Itoa(i + 1)
}

// Rate is one rating control. Configure it with the chainable methods; they may
// be called before each View.
type Rate struct {
	handlers ui.Handlers
	drawFn   func(*ui.DrawContext)

	count    int
	half     bool
	keep     bool
	readOnly bool
	size     float32
	color    gfx.Color

	value    *float32
	origin   gfx.Rect // where the control was drawn last
	hover    float32  // the score the pointer would choose; zero when it is elsewhere
	changed  bool     // the score changed since the last View
	reported bool     // the score changed since the paint before this one
}

// New returns a rating of five stars.
func New() *Rate {
	r := &Rate{count: 5, size: 20}
	r.handlers.Key = r.key
	r.handlers.Pointer = r.pointer
	r.drawFn = r.draw
	return r
}

// Count is the number of stars; five by default.
func (r *Rate) Count(count int) *Rate {
	r.count = max(count, 1)
	return r
}

// AllowHalf lets the score be a multiple of one half.
func (r *Rate) AllowHalf() *Rate {
	r.half = true
	return r
}

// KeepScore makes a click on the chosen score keep it, instead of clearing it.
func (r *Rate) KeepScore() *Rate {
	r.keep = true
	return r
}

// ReadOnly shows the score and takes no input.
func (r *Rate) ReadOnly() *Rate {
	r.readOnly = true
	return r
}

// Editable clears ReadOnly, for a page that enables editing later.
func (r *Rate) Editable() *Rate {
	r.readOnly = false
	return r
}

// Size is the width and height of a star in pixels; 20 by default.
func (r *Rate) Size(size float32) *Rate {
	r.size = max(size, 8)
	return r
}

// Color is the color of the chosen stars; DefaultColor by default.
func (r *Rate) Color(color gfx.Color) *Rate {
	r.color = color
	return r
}

// Changed reports whether the user chose a new score since the last paint.
func (r *Rate) Changed() bool { return r.reported }

const gap = 8

// step is the smallest change of the score.
func (r *Rate) step() float32 {
	if r.half {
		return 0.5
	}
	return 1
}

// View declares the rating at c, showing and editing *score. label names it for
// assistive technology. Declare the view on its own, not inside a Memo.
func (r *Rate) View(c ui.C, label string, score *float32) ui.Box {
	if r == nil {
		panic("rate: View needs its Rate")
	}
	if score == nil {
		panic("rate: View needs the score")
	}
	r.reported, r.changed = r.changed, false
	r.value = score
	*score = r.clamp(*score)
	r.handlers.Role = gfx.RoleGroup
	if r.readOnly {
		r.handlers.Role = gfx.RoleStatus
	}
	width := float32(r.count)*r.size + float32(r.count-1)*gap
	return ui.Control(c, label, &r.handlers).Size(width, r.size).Shrink(0).Draw(r.drawFn)
}

// clamp is score as one the rating can show: from zero to Count, in whole
// stars or halves.
func (r *Rate) clamp(score float32) float32 {
	if score != score { // NaN
		return 0
	}
	step := r.step()
	score = float32(math.Round(float64(score/step))) * step
	return min(max(score, 0), float32(r.count))
}

// choose makes score the chosen one and reports whether it changed.
func (r *Rate) choose(score float32) bool {
	score = r.clamp(score)
	if score == *r.value {
		return false
	}
	*r.value, r.changed = score, true
	return true
}

// pointedScore is the score a click at x on star i would choose.
func (r *Rate) pointedScore(i int, x float32) float32 {
	score := float32(i + 1)
	if r.half && x < r.starRect(r.origin, i).X+r.size/2 {
		score -= 0.5
	}
	return score
}

// starRect is the rectangle of star i within origin, the control's rectangle.
func (r *Rate) starRect(origin gfx.Rect, i int) gfx.Rect {
	return gfx.Rect{X: origin.X + float32(i)*(r.size+gap), Y: origin.Y, Width: r.size, Height: r.size}
}

// focusPart is the star the keyboard rests on: the one that holds the score, or
// the first when there is none.
func (r *Rate) focusPart(score float32) int {
	return min(max(int(math.Ceil(float64(score)))-1, 0), r.count-1)
}

func (r *Rate) pointer(event gfx.PointerEvent) gfx.EventResult {
	if r.readOnly || r.value == nil {
		return gfx.EventResult{}
	}
	i, onStar := event.Target.In(r.handlers.Parts())
	switch event.Kind {
	case gfx.PointerExit:
		if r.hover == 0 {
			return gfx.EventResult{}
		}
		r.hover = 0
		return gfx.EventResult{Repaint: true}
	case gfx.PointerMove:
		if !onStar {
			return gfx.EventResult{}
		}
		hover := r.pointedScore(i, event.X)
		if hover == r.hover {
			return gfx.EventResult{}
		}
		r.hover = hover
		return gfx.EventResult{Repaint: true}
	case gfx.PointerDown:
		if !onStar || event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		score := r.pointedScore(i, event.X)
		if score == *r.value && !r.keep {
			score = 0
		}
		r.choose(score)
		r.hover = 0
		return gfx.EventResult{Handled: true, Repaint: true, Focus: r.handlers.Parts().At(r.focusPart(*r.value)), FocusVisible: false}
	}
	return gfx.EventResult{}
}

func (r *Rate) key(event gfx.KeyEvent) gfx.EventResult {
	if r.readOnly || r.value == nil || event.Text != "" {
		return gfx.EventResult{}
	}
	score := *r.value
	switch event.Key {
	case gfx.KeyLeft, gfx.KeyDown:
		score -= r.step()
	case gfx.KeyRight, gfx.KeyUp:
		score += r.step()
	case gfx.KeyHome:
		score = 0
	case gfx.KeyEnd:
		score = float32(r.count)
	default:
		return gfx.EventResult{}
	}
	r.choose(score)
	return gfx.EventResult{Handled: true, Repaint: true, Focus: r.handlers.Parts().At(r.focusPart(*r.value)), FocusVisible: true}
}

// draw paints the stars and declares each as a part of the control. A star is
// painted empty, then filled over the score the pointer or the user's choice
// shows, with the half star clipped to its left half.
func (r *Rate) draw(d *ui.DrawContext) {
	if r.value == nil {
		return
	}
	r.origin = d.Rect
	canvas, theme := d.Canvas, d.Theme
	parts := r.handlers.Parts()
	shown := *r.value
	if r.hover > 0 && !r.readOnly {
		shown = r.hover
	}
	color := r.color
	if color == (gfx.Color{}) {
		color = DefaultColor
		if r.hover > 0 && !r.readOnly {
			color = hoverColor
		}
	}
	gray := theme.Muted.Mix(theme.Foreground, 0.16)
	rest := r.focusPart(*r.value)
	for i := range r.count {
		slot := r.starRect(d.Rect, i)
		star := slot
		if !r.readOnly {
			target := float32(0)
			if r.hover > float32(i) && r.hover <= float32(i+1) {
				target = 1
			}
			grown := 1 + canvas.Animate(parts.At(i), swellSlot, target, style.MotionFor(theme, swellMotion))*(swellScale-1)
			star = gfx.Rect{
				X: slot.X - slot.Width*(grown-1)/2, Y: slot.Y - slot.Height*(grown-1)/2,
				Width: slot.Width * grown, Height: slot.Height * grown,
			}
		}
		drawStar(canvas, star, gray)
		switch filled := min(max(shown-float32(i), 0), 1); {
		case filled >= 1:
			drawStar(canvas, star, color)
		case filled > 0:
			canvas.Clip(gfx.Rect{X: star.X, Y: star.Y, Width: star.Width * filled, Height: star.Height})
			drawStar(canvas, star, color)
			canvas.Unclip()
		}
		if r.readOnly {
			continue
		}
		if canvas.FocusVisible() == parts.At(i) {
			ring(canvas, theme, gfx.Rect{X: slot.X - 2, Y: slot.Y - 2, Width: slot.Width + 4, Height: slot.Height + 4})
		}
		// The stars are one radio group and one tab stop: the one that holds the score is checked
		// and takes the focus, and the arrow keys move it.
		canvas.HitWithOptions(parts.At(i), slot, name(i), gfx.HitOptions{
			Role: gfx.RoleRadio, Checked: *r.value > 0 && i == rest, SkipFocus: i != rest, SkipTab: i != rest,
			PosInSet: int32(i + 1), SetSize: int32(r.count),
		})
	}
}

// ring paints the focus ring around a star.
func ring(canvas *gfx.Canvas, theme *gfx.Theme, b gfx.Rect) {
	const width = float32(2)
	canvas.Fill(gfx.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: width}, theme.Ring)
	canvas.Fill(gfx.Rect{X: b.X, Y: b.Y + b.Height - width, Width: b.Width, Height: width}, theme.Ring)
	canvas.Fill(gfx.Rect{X: b.X, Y: b.Y, Width: width, Height: b.Height}, theme.Ring)
	canvas.Fill(gfx.Rect{X: b.X + b.Width - width, Y: b.Y, Width: width, Height: b.Height}, theme.Ring)
}
