package components

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// radioDotSlot is the slot of a radio's animated dot among those of its hit ID.
const radioDotSlot = 13

// RadioOption is one stable choice in a RadioGroup.
type RadioOption struct {
	ID       gfx.ID
	Label    string
	Disabled bool
	Invalid  bool
}

// RadioGroupOrientation selects row or column layout.
type RadioGroupOrientation uint8

const (
	RadioGroupVertical RadioGroupOrientation = iota
	RadioGroupHorizontal
)

// RadioGroup paints a single-selection set. Selection remains application
// state; each enabled option is an independently focusable stable hit.
type RadioGroup struct {
	canvas      *gfx.Canvas
	theme       gfx.Theme
	bounds      gfx.Rect
	options     []RadioOption
	selected    gfx.ID
	orientation RadioGroupOrientation
	disabled    bool
	// tabStop is the one option Tab reaches; the arrow helper can focus the
	// others, which are SkipTab.
	tabStop gfx.ID
}

// RadioGroupResult is what painting a radio group reports back.
type RadioGroupResult struct {
	canvas  *gfx.Canvas
	options []RadioOption
}

// Clicked returns the option whose click this paint is delivering, and false in
// every other paint (see gfx.Canvas.Clicked), so the code that declares the group
// is the code that moves the selection:
//
//	if id, ok := components.BeginRadioGroup(canvas, theme, bounds, options, selected).Paint().Clicked(); ok {
//		selected = id
//	}
func (result RadioGroupResult) Clicked() (gfx.ID, bool) {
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

// BeginRadioGroup starts a vertical radio group.
func BeginRadioGroup(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, options []RadioOption, selected gfx.ID) RadioGroup {
	group := RadioGroup{canvas: canvas, theme: theme, bounds: bounds, options: options, selected: selected}
	group.tabStop = group.rovingTabStop()
	return group
}

// rovingTabStop keeps the Tab stop on the option the user last focused, else on
// the selection, else on the first enabled option.
func (group RadioGroup) rovingTabStop() gfx.ID {
	enabled := func(option RadioOption) bool {
		return !group.disabled && !option.Disabled && !option.ID.IsZero()
	}
	focus := gfx.ID{}
	if group.canvas != nil {
		focus = group.canvas.FocusVisible()
	}
	for _, option := range group.options {
		if option.ID == focus && enabled(option) {
			return focus
		}
	}
	for _, option := range group.options {
		if option.ID == group.selected && enabled(option) {
			return group.selected
		}
	}
	for _, option := range group.options {
		if enabled(option) {
			return option.ID
		}
	}
	return gfx.ID{}
}

// Horizontal lays choices out in equal-width columns.
func (group RadioGroup) Horizontal() RadioGroup {
	group.orientation = RadioGroupHorizontal
	return group
}

// Disabled renders the complete group as inert.
func (group RadioGroup) Disabled() RadioGroup {
	group.disabled = true
	return group
}

// RadioGroupKeyDown applies radio-group keyboard navigation to current.
// Arrow keys wrap through enabled non-zero options. Physical Left and Right
// reverse in RTL. Base UI leaves Home and End to the page, so they are not
// owned here. The returned bool reports whether key is owned by the pattern.
func RadioGroupKeyDown(current gfx.ID, options []RadioOption, direction Direction, key gfx.Key) (gfx.ID, bool) {
	step := 0
	switch key {
	case gfx.KeyLeft:
		step = -1
		if direction.IsRTL() {
			step = 1
		}
	case gfx.KeyRight:
		step = 1
		if direction.IsRTL() {
			step = -1
		}
	case gfx.KeyUp:
		step = -1
	case gfx.KeyDown:
		step = 1
	default:
		return current, false
	}
	return nextEnabledRadioOption(current, options, step), true
}

func firstEnabledRadioOption(current gfx.ID, options []RadioOption, step int) gfx.ID {
	for index := 0; index < len(options); index++ {
		candidate := index
		if step < 0 {
			candidate = len(options) - 1 - index
		}
		option := options[candidate]
		if !option.ID.IsZero() && !option.Disabled {
			return option.ID
		}
	}
	return current
}

func nextEnabledRadioOption(current gfx.ID, options []RadioOption, step int) gfx.ID {
	if len(options) == 0 {
		return current
	}
	currentIndex := -1
	for index := range options {
		if options[index].ID == current {
			currentIndex = index
			break
		}
	}
	if currentIndex < 0 {
		return firstEnabledRadioOption(current, options, step)
	}
	for offset := 1; offset <= len(options); offset++ {
		index := (currentIndex + step*offset) % len(options)
		if index < 0 {
			index += len(options)
		}
		option := options[index]
		if !option.ID.IsZero() && !option.Disabled {
			return option.ID
		}
	}
	return current
}

// Paint draws choices and declares their hit regions. The circle sits on the
// left edge of its row and the label one item gap after it.
func (group RadioGroup) Paint() RadioGroupResult {
	result := RadioGroupResult{canvas: group.canvas, options: group.options}
	if group.canvas == nil || len(group.options) == 0 || group.bounds.Width <= 0 {
		return result
	}
	metrics := group.theme.Metrics
	rowHeight := metrics.ControlHeight
	gap := float32(12)
	if group.orientation == RadioGroupVertical && group.bounds.Height > 0 {
		available := group.bounds.Height - gap*float32(len(group.options)-1)
		if candidate := available / float32(len(group.options)); candidate > 0 {
			rowHeight = candidate
		}
	}
	if group.orientation == RadioGroupHorizontal && group.bounds.Height > 0 {
		rowHeight = group.bounds.Height
	}

	for index, option := range group.options {
		row := group.radioBounds(index, rowHeight, gap)
		enabled := !group.disabled && !option.Disabled && !option.ID.IsZero()
		focused := enabled && group.canvas.FocusVisible() == option.ID
		selected := !option.ID.IsZero() && option.ID == group.selected

		scale := group.theme.Metrics.ControlHeight / 32
		diameter := style.RadioDiameter * scale
		circle := gfx.Rect{X: row.X, Y: row.Y + (row.Height-diameter)/2, Width: diameter, Height: diameter}
		state := gfx.State{
			FocusVisible: focused, Disabled: group.disabled || option.Disabled, Invalid: option.Invalid,
			Hovered: enabled && group.canvas.Hovered() == option.ID,
		}
		look := style.RadioRecipe(&group.theme, selected, state)
		if look.RingWidth > 0 {
			group.canvas.Rounded(expand(circle, look.RingWidth), look.RingRadius, look.Ring)
		}
		paintBorderedWidth(group.canvas, group.theme, circle, diameter/2, look.BorderWidth, look.Border, look.Fill)
		// The disc inside the line shrinks to a dot as the option is picked and swells back as
		// another is.
		inner := diameter - 2*look.BorderWidth
		dot := style.RadioDotScale(selected)
		if !option.ID.IsZero() {
			dot = group.canvas.Animate(option.ID, radioDotSlot, dot, style.MotionFor(&group.theme, style.RadioMotion))
		}
		size := inner * dot
		group.canvas.Rounded(gfx.Rect{
			X: circle.X + (diameter-size)/2, Y: circle.Y + (diameter-size)/2, Width: size, Height: size,
		}, size/2, look.Mark.Over(group.theme.Background))
		foreground := group.theme.Foreground
		if group.disabled || option.Disabled {
			foreground.Alpha *= 0.50
		}
		group.canvas.Label(option.Label, gfx.Rect{
			X: circle.X + circle.Width + metrics.GapItem, Y: row.Y,
			Width:  row.X + row.Width - circle.X - circle.Width - metrics.GapItem,
			Height: row.Height,
		}, gfx.TextStyle{Size: metrics.FontSizeM, Weight: gfx.WeightMedium, Color: foreground})
		if !option.ID.IsZero() {
			group.canvas.HitWithOptions(option.ID, row, option.Label, gfx.HitOptions{
				Role: gfx.RoleRadio, Value: option.Label,
				Disabled: group.disabled || option.Disabled,
				Checked:  selected, Selected: selected,
				Invalid: option.Invalid,
				SkipTab: option.ID != group.tabStop,
			})
		}
	}
	return result
}

func (group RadioGroup) radioBounds(index int, rowHeight, gap float32) gfx.Rect {
	if group.orientation == RadioGroupHorizontal {
		count := float32(len(group.options))
		left := group.bounds.X + group.bounds.Width*float32(index)/count
		right := group.bounds.X + group.bounds.Width*float32(index+1)/count
		return gfx.Rect{X: left, Y: group.bounds.Y, Width: right - left, Height: rowHeight}
	}
	return gfx.Rect{
		X: group.bounds.X, Y: group.bounds.Y + float32(index)*(rowHeight+gap),
		Width: group.bounds.Width, Height: rowHeight,
	}
}
