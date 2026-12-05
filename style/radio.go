package style

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

// RadioDiameter is the width of a radio's circle at the default density; the circle is a
// 2 unit line around a plain surface, with a halo 24 across behind it.
const (
	RadioDiameter  = 14
	RadioLine      = 2
	RadioHaloReach = 5
)

// RadioDotScale is how big the dot inside a radio is, as a share of the room inside its line:
// full when the radio is off (the disc covers the primary ring it sits on) and shrunk to a
// small dot when it is on.
func RadioDotScale(chosen bool) float32 {
	if chosen {
		return 0.4
	}
	return 1
}

// RadioMotion is how the dot shrinks and swells: 0.3 s, passing its size a little.
var RadioMotion = gfx.Motion{Duration: 300 * time.Millisecond, Easing: gfx.EaseOvershoot}

// RadioRecipe is the look of a radio's circle in one state, as plain values. Mark is the color of
// the disc inside it (white on the primary fill, the surface itself when the radio is off).
// Hovered, FocusVisible, Invalid and Disabled of state are read, and chosen is whether the radio
// is the one picked. Like Arco Design's radio: a darker line and a halo under the pointer, a
// primary fill with a small white dot when chosen, and a pale tint when a chosen radio is disabled.
func RadioRecipe(theme *gfx.Theme, chosen bool, state gfx.State) CheckboxLook {
	scale := theme.Metrics.ControlHeight / 32
	dark := theme.Background.Red < 0.5
	look := CheckboxLook{
		Fill: theme.Background, Border: theme.Input, Mark: theme.Background,
		Radius: RadioDiameter / 2 * scale, BorderWidth: RadioLine * scale,
	}
	if dark {
		look.Fill = gfx.Color{Red: theme.Input.Red, Green: theme.Input.Green, Blue: theme.Input.Blue, Alpha: theme.Input.Alpha * 0.30}
		look.Mark = look.Fill
	}
	switch {
	case chosen && state.Disabled:
		look.Fill = theme.Primary.Mix(theme.Background, 0.55)
		look.Border = look.Fill
		look.Mark = theme.Muted
	case chosen:
		look.Fill, look.Border = theme.Primary, theme.Primary
		look.Mark = theme.PrimaryForeground
	case state.Disabled:
		look.Fill = theme.Muted
		look.Mark = theme.Muted
	}
	if state.Invalid {
		look.Border = theme.Danger
		look.Ring = gfx.Color{Red: theme.Danger.Red, Green: theme.Danger.Green, Blue: theme.Danger.Blue, Alpha: 0.20}
		if dark {
			look.Border.Alpha = 0.50
			look.Ring.Alpha = 0.40
		}
		focus := theme.Metrics.FocusRing() * scale
		look.RingWidth, look.RingRadius = focus, look.Radius+focus
	} else if !state.Disabled && (state.FocusVisible || state.Hovered && !chosen) {
		look.Ring = theme.Muted
		look.RingWidth, look.RingRadius = RadioHaloReach*scale, (RadioDiameter/2+RadioHaloReach)*scale
	}
	if theme.Background.Alpha >= 1 {
		look.Fill, look.Border = look.Fill.Over(theme.Background), look.Border.Over(theme.Background)
	}
	return look
}

// CheckboxMotion is the 0.3 s pop that passes its size a little, which a check, a radio's dot and a
// slider's thumb share: Arco Design's overshoot curve.
var CheckboxMotion = gfx.Motion{Duration: 300 * time.Millisecond, Easing: gfx.EaseOvershoot}

// SliderThumbExtent is the diameter of a slider's thumb at rest, a ring 12 across on a 2 unit road. The
// thumb's center travels from half of it inside one end of the track to half of it inside the other.
const SliderThumbExtent = 12
