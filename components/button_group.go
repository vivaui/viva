package components

import "github.com/vivaui/viva/gfx"

// ButtonGroupOption describes one stable grouped action.
type ButtonGroupOption struct {
	ID       gfx.ID
	Label    string
	Variant  ButtonVariant
	Disabled bool
	// Icon is the leading glyph. IconOnly keeps Label as the accessible name
	// and tooltip without painting it. Selected exposes the caller's choice.
	Icon     gfx.Icon
	IconOnly bool
	Selected bool
	// Outline draws the option on a rim, as components.Button.Outline does.
	Outline bool
}

// ButtonGroupOrientation selects a row or column of connected actions.
type ButtonGroupOrientation uint8

const (
	ButtonGroupHorizontal ButtonGroupOrientation = iota
	ButtonGroupVertical
)

// ButtonGroup paints related actions as one connected control. Each action
// takes its colors from the same recipe as a Button of its variant, so a group
// can hold any of them.
type ButtonGroup struct {
	canvas      *gfx.Canvas
	theme       gfx.Theme
	bounds      gfx.Rect
	options     []ButtonGroupOption
	orientation ButtonGroupOrientation
	disabled    bool
}

// ButtonGroupResult is what painting a button group reports back.
type ButtonGroupResult struct {
	canvas  *gfx.Canvas
	options []ButtonGroupOption
}

// Clicked returns the action whose click this paint is delivering, and false in
// every other paint (see gfx.Canvas.Clicked).
func (result ButtonGroupResult) Clicked() (gfx.ID, bool) {
	if result.canvas == nil {
		return gfx.ID{}, false
	}
	for _, option := range result.options {
		if result.canvas.Clicked(option.ID) {
			return option.ID, true
		}
	}
	return gfx.ID{}, false
}

// Vertical stacks connected actions and collapses adjoining horizontal borders.
func (group ButtonGroup) Vertical() ButtonGroup {
	group.orientation = ButtonGroupVertical
	return group
}

// BeginButtonGroup starts a grouped action declaration.
func BeginButtonGroup(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, options []ButtonGroupOption) ButtonGroup {
	return ButtonGroup{canvas: canvas, theme: theme, bounds: bounds, options: options}
}

// Disabled renders every action as inert.
func (group ButtonGroup) Disabled() ButtonGroup {
	group.disabled = true
	return group
}

// Paint draws the actions side by side, rounded only at the group's outer
// corners, with a hairline between neighbours and a shared outline when any of
// them is an outline button.
func (group ButtonGroup) Paint() ButtonGroupResult {
	result := ButtonGroupResult{canvas: group.canvas, options: group.options}
	if group.canvas == nil || len(group.options) == 0 || group.bounds.Width <= 0 {
		return result
	}
	if group.bounds.Height <= 0 {
		group.bounds.Height = group.theme.Metrics.ControlHeight
		if group.orientation == ButtonGroupVertical {
			group.bounds.Height *= float32(len(group.options))
		}
	}
	metrics := group.theme.Metrics
	radius := metrics.RadiusControl
	count := len(group.options)
	vertical := group.orientation == ButtonGroupVertical
	framed := false
	for index, option := range group.options {
		framed = framed || option.Variant == ButtonDefault || option.Outline
		if !group.disabled && !option.Disabled && !option.ID.IsZero() && group.canvas.FocusVisible() == option.ID {
			ring, _ := buttonRing(&group.theme, option.Variant, false)
			focus := group.theme.Metrics.FocusRing()
			halo := expand(group.optionBounds(index, float32(count)), focus)
			// The halo is a disc under an action that paints an opaque fill; an action
			// with no fill of its own gets it as a line, or the disc would fill the
			// action's whole surface.
			style := buttonStyleFor(&group.theme, option.Variant, option.Outline, group.canvas.Hovered() == option.ID, group.canvas.Pressed() == option.ID)
			if style.filled && style.background.Alpha >= 1 {
				group.canvas.Rounded(halo, radius+focus, ring)
			} else {
				group.canvas.RoundedOutline(halo, radius+focus, focus, ring)
			}
		}
	}
	// The outline goes down first and the actions are painted inside it.
	if framed {
		group.canvas.Elevate(group.bounds, radius, gfx.ShadowXS) // the outline buttons' shadow-xs
		paintBordered(group.canvas, group.theme, group.bounds, radius, outlineBorder(&group.theme), gfx.Color{})
		radius = max(radius-1, 0)
	}
	for index, option := range group.options {
		bounds := group.optionBounds(index, float32(count))
		surface := joinedSurface(bounds, index, count, vertical, framed)
		inert := group.disabled || option.Disabled || option.ID.IsZero()
		style := buttonStyleFor(&group.theme, option.Variant, option.Outline,
			!inert && group.canvas.Hovered() == option.ID, !inert && group.canvas.Pressed() == option.ID)
		fill := style.background
		if !style.filled {
			fill.Alpha = 0
		}
		if group.disabled || option.Disabled {
			fill.Alpha *= 0.50
			style.foreground.Alpha *= 0.50
		}
		paintJoinedSurface(group.canvas, surface, radius, fill, index, count, vertical)
		hint := PaintButtonContent(group.canvas, bounds, ButtonContent{
			Label: option.Label, Icon: option.Icon, IconOnly: option.IconOnly,
			FontSize: metrics.FontSizeM, Weight: gfx.WeightMedium, Color: style.foreground,
			Gap: buttonIconGap, Height: bounds.Height, Underlined: style.underlined,
		})
		if !option.ID.IsZero() {
			group.canvas.HitWithOptions(option.ID, bounds, option.Label, gfx.HitOptions{
				Role: gfx.RoleButton, Disabled: group.disabled || option.Disabled,
				Selected: option.Selected, Hint: hint,
			})
		}
		if index > 0 {
			paintJoinedSeparator(group.canvas, surface, group.theme.Input, vertical)
		}
	}
	return result
}

func (group ButtonGroup) optionBounds(index int, count float32) gfx.Rect {
	if group.orientation == ButtonGroupVertical {
		top := group.bounds.Y + group.bounds.Height*float32(index)/count
		bottom := group.bounds.Y + group.bounds.Height*float32(index+1)/count
		return gfx.Rect{X: group.bounds.X, Y: top, Width: group.bounds.Width, Height: bottom - top}
	}
	left := group.bounds.X + group.bounds.Width*float32(index)/count
	right := group.bounds.X + group.bounds.Width*float32(index+1)/count
	return gfx.Rect{X: left, Y: group.bounds.Y, Width: right - left, Height: group.bounds.Height}
}

// paintJoinedSurface fills item index of count in a connected group: rounded on
// the corners that are the group's own, square where it meets a neighbour. There
// is no per-corner rounding, so the end items are drawn as a rounded rectangle
// grown past their square side and clipped back to their bounds.
func paintJoinedSurface(canvas *gfx.Canvas, bounds gfx.Rect, radius float32, color gfx.Color, index, count int, vertical bool) {
	if count == 1 {
		canvas.Rounded(bounds, radius, color)
		return
	}
	if index > 0 && index < count-1 {
		canvas.Fill(bounds, color)
		return
	}
	grown := bounds
	switch {
	case vertical:
		grown.Height += radius
		if index > 0 {
			grown.Y -= radius
		}
	default:
		grown.Width += radius
		if index > 0 {
			grown.X -= radius
		}
	}
	canvas.Clip(bounds)
	canvas.Rounded(grown, radius, color)
	canvas.Unclip()
}

// joinedSurface is the part of item index's bounds the item paints on. A framed
// group's outline takes the pixel along its outer edge, so the items lie inside
// it.
func joinedSurface(bounds gfx.Rect, index, count int, vertical, framed bool) gfx.Rect {
	if !framed {
		return bounds
	}
	if vertical {
		bounds.X, bounds.Width = bounds.X+1, bounds.Width-2
		if index == 0 {
			bounds.Y, bounds.Height = bounds.Y+1, bounds.Height-1
		}
		if index == count-1 {
			bounds.Height--
		}
		return bounds
	}
	bounds.Y, bounds.Height = bounds.Y+1, bounds.Height-2
	if index == 0 {
		bounds.X, bounds.Width = bounds.X+1, bounds.Width-1
	}
	if index == count-1 {
		bounds.Width--
	}
	return bounds
}

// paintJoinedSeparator draws the hairline on the leading edge of a connected
// group's item.
func paintJoinedSeparator(canvas *gfx.Canvas, bounds gfx.Rect, color gfx.Color, vertical bool) {
	if vertical {
		canvas.Fill(gfx.Rect{X: bounds.X, Y: bounds.Y - 0.5, Width: bounds.Width, Height: 1}, color)
		return
	}
	canvas.Fill(gfx.Rect{X: bounds.X - 0.5, Y: bounds.Y, Width: 1, Height: bounds.Height}, color)
}
