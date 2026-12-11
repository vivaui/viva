package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// Radio adds one option of a radio group, shadcn's RadioGroupItem with its label: a
// 16 pixel circle that is filled with the primary color and holds a dot while *value is
// option, and the label after it. A click sets *value to option (RadioBase's rules), and
// the focus moving onto it with the arrow keys of a RadioGroup chooses it, as a native
// radio group does. Name it with a Key when the options are reordered; WithID gives it
// an identity the application already names, so an initial focus, the application's own
// routing or a test can address it.
//
//	ui.Radio(&m.plan, Monthly, "Monthly")
//	ui.Radio(&m.ungroup, false, "Keep hosts in the parent", ui.WithID(hitKeepParent))
func Radio[T comparable](Value *T, option T, Label string, opts ...Option) Box {
	c := current()

	id := namedBy("Radio", opts)
	if id.IsZero() {
		id = c.page.ControlID(pkRadio)
	}
	return radio(id, Value, option, Label)
}

func radio[T comparable](ID gfx.ID, Value *T, option T, Label string) Box {
	c := current()

	th := c.f.Palette
	m := th.Metrics
	b := c.f.RadioBase(ID, Label, *Value == option)
	choose(b, Value, option)
	// The arrow keys of a RadioGroup move the focus, and with it the choice: the
	// focus is read, not the hover, which the halo below follows as it is painted.
	if canvas := c.f.Surface; canvas != nil && canvas.FocusVisible() == ID && *Value != option {
		*Value = option
	}
	chosen := *Value == option
	disabled := c.f.Disabled(b.N())
	look := style.RadioRecipe(&th, chosen, gfx.State{Disabled: disabled})
	// The halo the keyboard's focus, and the pointer over an option not chosen,
	// put around the circle: looks the paint resolves for the option's state, so a
	// hover changes no declaration (base/reuse.go).
	halo := style.RadioRecipe(&th, chosen, gfx.State{FocusVisible: true})
	diameter := style.RadioDiameter * m.ControlHeight / 32
	b.Height(m.ControlHeight).Gap(m.GapItem).Children(func() {
		circle := Row().Width(diameter).Height(diameter).Shrink(0).Radius(diameter/2).
			Border(look.BorderWidth, look.Border).Background(look.Fill).
			Items(Center).Justify(Center)
		if look.RingWidth > 0 {
			circle = circle.Ring(look.RingWidth, look.Ring)
		}
		if !disabled && halo.RingWidth > 0 {
			ring := Look{}.Ring(halo.RingWidth, halo.Ring)
			circle = circle.StateFrom(b).Focus(ring)
			if !chosen {
				circle = circle.Hover(ring)
			}
		}
		// The disc inside the line shrinks to a dot as the option is chosen and swells back
		// as another is: one animated value, kept for the option's own identity.
		inner := diameter - 2*look.BorderWidth
		dot := style.RadioDotScale(chosen)
		if canvas := c.f.Surface; canvas != nil && !ID.IsZero() {
			dot = canvas.Animate(ID, radioDotSlot, dot, style.MotionFor(&th, style.RadioMotion))
		}
		circle.Children(func() {
			Row().Width(inner * dot).Height(inner * dot).Radius(inner * dot / 2).Background(look.Mark).Shrink(0)
		})
		Text(Label).FontSize(m.FontSizeM).Weight(gfx.WeightMedium).Ellipsis()
	})
	return b
}

// radioDotSlot is the slot of a radio's animated dot among those of its identity.
const radioDotSlot = 13

// RadioGroup adds a column for the Radio options inside it: Tab reaches the chosen one
// (else the first) and goes on out of the group, and the arrow keys move the focus,
// and with it the choice, among them.
//
//	ui.RadioGroup().Children(func() {
//		ui.Key("m")
//		ui.Radio(&m.plan, Monthly, "Monthly")
//		ui.Key("y")
//		ui.Radio(&m.plan, Yearly, "Yearly")
//	})
func RadioGroup() Box {
	return Column().Gap(12).FocusGroup(FocusBoth)
}
