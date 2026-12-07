package style

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

// SwitchType is the shape of a switch.
type SwitchType uint8

const (
	// SwitchTypeCircle is a pill with a round thumb: the default.
	SwitchTypeCircle SwitchType = iota
	// SwitchTypeRound is a rounded rectangle with a square thumb.
	SwitchTypeRound
	// SwitchTypeLine is a thin line with a round thumb that stands out of it.
	SwitchTypeLine
)

// SwitchMotion is how a switch's thumb slides and its track changes color: 0.2 s, a quick start and
// a soft stop. The engine and the control both animate the same value, so they share the curve.
var SwitchMotion = gfx.Motion{Duration: 200 * time.Millisecond, Easing: gfx.EaseSettle}

// MotionFor is motion as the theme's own speed has it: the durations here are for a theme whose
// Transition is the default 150 ms, and a theme that sets another one runs them faster or slower
// in proportion. A theme whose Transition has no duration (a hand-built one that left the motion
// tokens out) stays still, so a control's own motion follows it.
func MotionFor(theme *gfx.Theme, motion gfx.Motion) gfx.Motion {
	if theme.Transition.Duration <= 0 {
		return gfx.Motion{}
	}
	motion.Duration = time.Duration(float64(motion.Duration) * float64(theme.Transition.Duration) / float64(gfx.DefaultMotion().Duration))
	return motion
}
