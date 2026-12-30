package components

import (
	"time"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

type CheckboxLook = style.CheckboxLook

// Checkbox paints one official shadcn checkable control. State remains owned
// by the caller and is exposed through a stable typed hit.
type Checkbox struct {
	canvas    *gfx.Canvas
	theme     gfx.Theme
	id        gfx.ID
	bounds    gfx.Rect
	hitBounds gfx.Rect
	label     string
	// unpaintedSurface is set when the caller's engine paints the box's fill,
	// border, shadow and ring; Paint then draws only the mark and the hit.
	unpaintedSurface bool
	// markColor overrides the recipe's mark when hasMarkColor is set.
	markColor    gfx.Color
	hasMarkColor bool
	// explicitBounds keeps the caller's bounds for the box instead of the
	// control's 16px extent, for an element that set a width or height.
	explicitBounds bool
	checked        bool
	// indeterminate is Base UI's mixed state: the box shows a dash and the
	// accessibility value is "mixed", whatever checked says.
	indeterminate bool
	focused       bool
	invalid       bool
	disabled      bool
	// recipe, when set, replaces CheckboxRecipe; see Button.Recipe.
	recipe func(gfx.Theme, gfx.State) CheckboxLook
}

// BeginCheckbox starts a checkbox declaration. Bounds provide only the visual
// origin; the official visual remains 16px at default density. ID zero is
// preview-only.
func BeginCheckbox(canvas *gfx.Canvas, theme gfx.Theme, id gfx.ID, bounds gfx.Rect, checked bool) Checkbox {
	focused := false
	if canvas != nil && !id.IsZero() {
		focused = canvas.FocusVisible() == id
	}
	return Checkbox{
		canvas: canvas, theme: theme, id: id, bounds: bounds,
		label: "checkbox", checked: checked, focused: focused,
	}
}

// Recipe replaces the theme's checkbox recipe for this checkbox. A nil recipe
// keeps the theme's.
func (checkbox Checkbox) Recipe(recipe func(gfx.Theme, gfx.State) CheckboxLook) Checkbox {
	checkbox.recipe = recipe
	return checkbox
}

// Label sets the accessible name without changing visual geometry.
func (checkbox Checkbox) Label(label string) Checkbox {
	checkbox.label = label
	return checkbox
}

// HitBounds makes an enclosing label or selection card activate this checkbox.
// The visual square keeps its normal position and size; zero bounds use the
// default enlarged target. The entire target exposes one checkbox semantic hit,
// so it replaces the square's target rather than adding to it: the rect must
// contain the square, and it must not cover other interactive hits painted
// after this checkbox, because the later hit wins. Canvas.HitLabel is the other
// way to make an enclosing region activate a control; it keeps the control's
// own bounds and exposes the region as that control's label, so prefer it when
// the semantic target should stay the square.
// UnpaintedSurface declares that the caller paints the box's own fill, border,
// shadow and ring, as the page's engine does; Paint then draws the mark, as the
// control's own graphic, and its hit.
func (checkbox Checkbox) UnpaintedSurface() Checkbox {
	checkbox.unpaintedSurface = true
	return checkbox
}

// ExplicitBounds keeps the bounds BeginCheckbox was given as the box instead
// of the control's extent; the element sizes the box then.
func (checkbox Checkbox) ExplicitBounds() Checkbox {
	checkbox.explicitBounds = true
	return checkbox
}

// MarkColor paints the check or dash in color instead of the recipe's mark.
func (checkbox Checkbox) MarkColor(color gfx.Color) Checkbox {
	checkbox.markColor, checkbox.hasMarkColor = color, true
	return checkbox
}

func (checkbox Checkbox) HitBounds(bounds gfx.Rect) Checkbox {
	checkbox.hitBounds = bounds
	return checkbox
}

// Indeterminate paints Base UI's mixed state: a primary box with a dash,
// exposed as aria-checked="mixed". It takes precedence over Checked.
func (checkbox Checkbox) Indeterminate() Checkbox {
	checkbox.indeterminate = true
	return checkbox
}

// Invalid applies the official destructive validation border and ring.
func (checkbox Checkbox) Invalid() Checkbox {
	checkbox.invalid = true
	return checkbox
}

// Disabled paints the official 50% opacity state and retains disabled
// accessibility semantics for nonzero IDs.
func (checkbox Checkbox) Disabled() Checkbox {
	checkbox.disabled = true
	return checkbox
}

// CheckboxResult is what painting reports back; Clicked is true in the event pass of a
// click on the control (see gfx.Canvas.Clicked), so the code that declares it
// handles it.
type CheckboxResult struct {
	canvas *gfx.Canvas
	id     gfx.ID
}

// Clicked reports whether this paint is delivering a click on the control.
func (result CheckboxResult) Clicked() bool {
	return result.canvas != nil && result.canvas.Clicked(result.id)
}

// CheckboxHitExtent is the width and height of the interaction region Paint
// declares around a checkbox at the theme's density. A layout that gives a
// checkbox this much room can center the square inside it and keep adjacent
// checkboxes' hit regions from overlapping.
func CheckboxHitExtent(theme gfx.Theme) (width, height float32) {
	side := CheckboxExtent(theme)
	scale := theme.Metrics.ControlHeight / 32
	return side + 24*scale, side + 16*scale
}

// Paint draws the checkbox and declares its enlarged desktop hit region.
func (checkbox Checkbox) Paint() CheckboxResult {
	result := CheckboxResult{canvas: checkbox.canvas, id: checkbox.id}
	if checkbox.canvas == nil {
		return result
	}
	if !checkbox.explicitBounds || checkbox.bounds.Width <= 0 || checkbox.bounds.Height <= 0 {
		checkbox.bounds.Width = CheckboxExtent(checkbox.theme)
		checkbox.bounds.Height = checkbox.bounds.Width
	}

	state := gfx.State{
		Checked: checkbox.checked, Mixed: checkbox.indeterminate, FocusVisible: checkbox.focused,
		Invalid: checkbox.invalid, Disabled: checkbox.disabled,
	}
	if !checkbox.id.IsZero() {
		state.Hovered = checkbox.canvas.Hovered() == checkbox.id
	}
	look := checkboxRecipe(&checkbox.theme, state)
	if checkbox.recipe != nil {
		look = checkbox.recipe(checkbox.theme, state)
	}
	if checkbox.hasMarkColor {
		look.Mark = checkbox.markColor
	}
	if !checkbox.unpaintedSurface {
		checkbox.canvas.Elevate(checkbox.bounds, look.Radius, look.Shadow)
		if look.RingWidth > 0 {
			ringRadius := look.RingRadius
			if ringRadius <= 0 {
				ringRadius = look.Radius + look.RingWidth
			}
			checkbox.canvas.Rounded(expand(checkbox.bounds, look.RingWidth), ringRadius, look.Ring)
		}
		paintBorderedWidth(checkbox.canvas, checkbox.theme, checkbox.bounds, look.Radius, max(look.BorderWidth, 1), look.Border, look.Fill)
	}
	paintCheckboxContent(checkbox.canvas, &checkbox.theme, checkbox.id, checkbox.bounds, checkbox.hitBounds, checkbox.label, state, look)
	return result
}

// PaintCheckboxContent paints the animated mark and registers the semantic
// target for a checkbox whose surface has already been painted. A zero target
// uses the normal enlarged desktop hit area.
func PaintCheckboxContent(canvas *gfx.Canvas, theme *gfx.Theme, id gfx.ID, bounds, target gfx.Rect, label string, state gfx.State, mark gfx.Color) {
	// Keep the standard alignment of UnpaintedSurface().MarkColor(mark)
	// even when the enclosing surface has a custom radius.
	if canvas == nil || theme == nil {
		return
	}
	paintCheckboxContent(canvas, theme, id, bounds, target, label, state, CheckboxLook{Mark: mark, Radius: checkboxRadius(theme)})
}

func checkboxRadius(theme *gfx.Theme) float32 { return 4 * (theme.Metrics.ControlHeight / 32) }

func paintCheckboxContent(canvas *gfx.Canvas, theme *gfx.Theme, id gfx.ID, bounds, target gfx.Rect, label string, state gfx.State, look CheckboxLook) {
	// The check and the dash pop in and out rather than switching: each is animated on
	// its own, so going from mixed to checked trades one for the other.
	check, dash := float32(0), float32(0)
	if state.Mixed {
		dash = 1
	} else if state.Checked {
		check = 1
	}
	if !id.IsZero() {
		motion := style.MotionFor(theme, checkboxMotion)
		check = canvas.Animate(id, checkboxCheckSlot, check, motion)
		dash = canvas.Animate(id, checkboxDashSlot, dash, motion)
	}
	if dash > 0 || check > 0 {
		PaintCheckboxMarkScaled(canvas, canvas.SnapBox(bounds, look.Radius), check, dash, look.Mark)
	}
	if !id.IsZero() {
		scale := theme.Metrics.ControlHeight / 32
		hitBounds := gfx.Rect{
			X: bounds.X - 12*scale, Y: bounds.Y - 8*scale,
			Width: bounds.Width + 24*scale, Height: bounds.Height + 16*scale,
		}
		if target.Width > 0 && target.Height > 0 {
			hitBounds = target
		}
		canvas.HitWithOptions(id, hitBounds, label, gfx.HitOptions{
			Role: gfx.RoleCheckbox, Disabled: state.Disabled,
			Checked: state.Checked && !state.Mixed, Mixed: state.Mixed,
			Invalid: state.Invalid,
		})
	}
}

// The check is a vector, not a character. A ✓ set in a font is whatever the system's
// fonts hold for it: a different shape, weight and place in the line box on each
// platform (Segoe UI Symbol's is a tall calligraphic stroke, SF's a short one), and none
// is the Lucide mark the other icons are drawn with. A path is the same on all of them.
var checkIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	// Center the visible path on y=12 too: the original y=6..17 glyph sits
	// half a view-box unit above the center of its 24-unit canvas.
	gfx.MoveTo(20, 6.5), gfx.LineTo(9, 17.5), gfx.LineTo(4, 12.5),
}}

// paintCheck draws a check mark size pixels square, centered in bounds.
func paintCheck(canvas *gfx.Canvas, bounds gfx.Rect, size float32, color gfx.Color) {
	canvas.DrawIcon(checkIcon, gfx.Rect{X: bounds.X + (bounds.Width-size)/2, Y: bounds.Y + (bounds.Height-size)/2, Width: size, Height: size}, color)
}

// CheckboxLook is the look of a checkbox in one state.

// CheckboxRecipe resolves the look of a checkbox. Checked, Mixed, FocusVisible, Invalid and
// Disabled of state are read; a checked or mixed box takes the primary color whatever else
// is true of it.
func CheckboxRecipe(theme gfx.Theme, state gfx.State) CheckboxLook {
	return checkboxRecipe(&theme, state)
}

// checkboxRecipe is the recipe for a theme that is not to be copied: the controls paint every frame,
// and a Theme is large.
//
// The box follows Arco Design's: a 2 unit line around a plain surface that darkens when the
// pointer is over it, a halo behind an unchecked box under the pointer and behind any box
// the keyboard is on, a primary fill with no line when it is on, and a disabled box in a
// pale tint with the mark in the surface's color.
func checkboxRecipe(theme *gfx.Theme, state gfx.State) CheckboxLook {
	scale := theme.Metrics.ControlHeight / 32
	on := state.Checked || state.Mixed
	look := CheckboxLook{
		Fill: theme.Background, Border: theme.Input, Mark: theme.PrimaryForeground,
		Radius: checkboxRadius(theme), BorderWidth: 2 * scale,
	}
	if isDark(theme) {
		look.Fill = scaledAlpha(theme.Input, 0.30)
	}
	switch {
	case on && state.Disabled:
		look.Fill = theme.Primary.Mix(theme.Background, 0.55)
		look.Border = look.Fill
		look.Mark = theme.Muted
	case on:
		look.Fill, look.Border = theme.Primary, theme.Primary
	case state.Disabled:
		look.Fill = theme.Muted
	case state.Hovered:
		look.Border = theme.Input.Mix(theme.Foreground, 0.14)
	}
	if state.Invalid && !on {
		look.Border = invalidBorder(theme)
	}
	if state.Invalid {
		look.Ring = invalidRing(theme)
		focus := theme.Metrics.FocusRing() * scale
		look.RingWidth, look.RingRadius = focus, look.Radius+focus
	} else if !state.Disabled && (state.FocusVisible || state.Hovered && !on) {
		// The halo is a disc 24 across behind the 14 box.
		look.Ring = theme.Muted
		look.RingWidth, look.RingRadius = 5*scale, 12*scale
	}
	if theme.Background.Alpha >= 1 {
		look.Fill, look.Border = look.Fill.Over(theme.Background), look.Border.Over(theme.Background)
	}
	return look
}

// checkboxMotion is how the check or dash pops in: 0.3 s, passing its size a little.
var checkboxMotion = gfx.Motion{Duration: 300 * time.Millisecond, Easing: gfx.EaseOvershoot}

// Slots of a checkbox's animated marks among those of its hit ID.
const (
	checkboxCheckSlot = 11
	checkboxDashSlot  = 12
)

// The check, drawn on a 24 unit grid as a stroked polyline of the Arco check: its corner low
// and left of center, its long arm reaching the upper right. It scales about a point at three
// quarters of its height, so it grows out of its corner.
var (
	checkboxCheckIcon = gfx.Icon{ViewBox: 24, Stroke: 3.05, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(2.8, 13.2), gfx.LineTo(8.7, 19.5), gfx.LineTo(20.9, 4.5),
	}}
	checkboxCheckAnchor = gfx.Point{X: 12, Y: 17}
)

// PaintCheckboxMark draws the mark of a checkbox in bounds, the box: a dash when mixed,
// a check when checked, nothing otherwise, each at full size.
func PaintCheckboxMark(canvas *gfx.Canvas, bounds gfx.Rect, state gfx.State, color gfx.Color) {
	check, dash := float32(0), float32(0)
	switch {
	case state.Mixed:
		dash = 1
	case state.Checked:
		check = 1
	}
	PaintCheckboxMarkScaled(canvas, bounds, check, dash, color)
}

// PaintCheckboxMarkScaled draws the check at the scale check and the dash at the scale dash, 0
// to about 1: the middle of a pop-in, which passes 1 a little. A box that animates its own
// state passes the values canvas.Animate gives it.
func PaintCheckboxMarkScaled(canvas *gfx.Canvas, bounds gfx.Rect, check, dash float32, color gfx.Color) {
	side := min(bounds.Width, bounds.Height)
	if dash > 0.01 {
		width, height := side*6/14*dash, side*2/14*dash
		canvas.Rounded(gfx.Rect{
			X: bounds.X + (bounds.Width-width)/2, Y: bounds.Y + (bounds.Height-height)/2,
			Width: width, Height: height,
		}, min(side*0.5/14, height/2), color)
	}
	if check > 0.01 {
		icon := side * 8 / 14
		canvas.DrawIconTransformed(checkboxCheckIcon, gfx.Rect{
			X: bounds.X + (bounds.Width-icon)/2, Y: bounds.Y + (bounds.Height-icon)/2, Width: icon, Height: icon,
		}, color, gfx.IconTransform{Scale: check, Anchor: &checkboxCheckAnchor})
	}
}
func CheckboxExtent(theme gfx.Theme) float32 { return base.CheckboxExtent(theme) }
