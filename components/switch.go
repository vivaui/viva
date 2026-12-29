package components

import (
	"time"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

type SwitchLook = style.SwitchLook

// SwitchType is the shape of a switch, as in Arco Design.
type SwitchType = style.SwitchType

const (
	// SwitchTypeCircle is a pill with a round thumb: the default.
	SwitchTypeCircle = style.SwitchTypeCircle
	// SwitchTypeRound is a rounded rectangle with a square thumb.
	SwitchTypeRound = style.SwitchTypeRound
	// SwitchTypeLine is a thin line with a round thumb that stands out of it.
	SwitchTypeLine = style.SwitchTypeLine
)

// SwitchSize selects the default or small switch geometry.
type SwitchSize uint8

const (
	SwitchSizeMedium SwitchSize = iota
	SwitchSizeSmall
)

// SwitchCheckedSlot is the animation slot holding a switch thumb's travel toward
// on; a caller painting the track from the same look asks Canvas.Animate for it.
const SwitchCheckedSlot uint8 = base.SwitchCheckedSlot

// switchSlotChecked is the animation slot holding thumb travel, 0 (off) to 1 (on).
const switchSlotChecked uint8 = 0

// Switch paints one two-state toggle with caller-owned state. When the
// runtime provides a frame clock, a change of the checked value slides the
// thumb and fades the track over the theme's Transition; the caller still
// passes only the destination state.
type Switch struct {
	canvas    *gfx.Canvas
	theme     gfx.Theme
	id        gfx.ID
	bounds    gfx.Rect
	label     string
	hitBounds gfx.Rect
	cursor    gfx.PointerCursor
	// unpaintedSurface is set when the caller's engine paints the track's fill,
	// border, shadow and ring; Paint then draws only the thumb and the hit.
	unpaintedSurface bool
	// thumbColor overrides the recipe's thumb when hasThumbColor is set.
	thumbColor    gfx.Color
	hasThumbColor bool
	checked       bool
	focused       bool
	invalid       bool
	size          SwitchSize
	disabled      bool
	loading       bool
	kind          SwitchType
	// checkedText and uncheckedText are shown in the track on the side the thumb is not on;
	// checkedIcon and uncheckedIcon in the thumb. Zero values show nothing.
	checkedText, uncheckedText string
	checkedIcon, uncheckedIcon gfx.Icon
	// recipe, when set, replaces SwitchRecipe; see Button.Recipe.
	recipe func(gfx.Theme, gfx.State, float32) SwitchLook
}

// BeginSwitch starts a switch declaration. Zero-sized bounds select official
// preset geometry. ID zero is a static preview and declares no hit.
func BeginSwitch(canvas *gfx.Canvas, theme gfx.Theme, id gfx.ID, bounds gfx.Rect, checked bool) Switch {
	focused := false
	if canvas != nil && !id.IsZero() {
		focused = canvas.FocusVisible() == id
	}
	return Switch{
		canvas: canvas, theme: theme, id: id, bounds: bounds,
		label: "switch", checked: checked, focused: focused,
	}
}

// Recipe replaces the theme's switch recipe for this switch, progress being
// how far the thumb has travelled from off to on. A nil recipe keeps the
// theme's.
func (switchControl Switch) Recipe(recipe func(gfx.Theme, gfx.State, float32) SwitchLook) Switch {
	switchControl.recipe = recipe
	return switchControl
}

// Small selects the official compact switch size.
func (switchControl Switch) Small() Switch {
	switchControl.size = SwitchSizeSmall
	return switchControl
}

// Type selects the shape of the switch: circle (the default), round or line.
func (switchControl Switch) Type(kind SwitchType) Switch {
	switchControl.kind = kind
	return switchControl
}

// Text shows checked in the track while the switch is on and unchecked while it is off, on the
// side away from the thumb. The track grows to hold the text.
func (switchControl Switch) Text(checked, unchecked string) Switch {
	switchControl.checkedText, switchControl.uncheckedText = checked, unchecked
	return switchControl
}

// Icons draws checked in the thumb while the switch is on and unchecked while it is off.
func (switchControl Switch) Icons(checked, unchecked gfx.Icon) Switch {
	switchControl.checkedIcon, switchControl.uncheckedIcon = checked, unchecked
	return switchControl
}

// Loading marks the switch busy: a spinner turns in the thumb, the colors pale, and the
// switch ignores the pointer and the keyboard until the work is done.
func (switchControl Switch) Loading() Switch {
	switchControl.loading = true
	return switchControl
}

// Label sets the accessible name without painting text.
func (switchControl Switch) Label(label string) Switch {
	switchControl.label = label
	return switchControl
}

// Cursor sets the pointer shape over the switch.
func (switchControl Switch) Cursor(cursor gfx.PointerCursor) Switch {
	switchControl.cursor = cursor
	return switchControl
}

// Invalid applies the official destructive validation border and ring.
func (switchControl Switch) Invalid() Switch {
	switchControl.invalid = true
	return switchControl
}

// Disabled paints the official 50% opacity state and retains disabled
// accessibility semantics for nonzero IDs.
func (switchControl Switch) Disabled() Switch {
	switchControl.disabled = true
	return switchControl
}

// SwitchResult is what painting reports back; Clicked is true in the event pass of a
// click on the control (see gfx.Canvas.Clicked), so the code that declares it
// handles it.
type SwitchResult struct {
	canvas  *gfx.Canvas
	id      gfx.ID
	loading bool
	// Thumb is where the thumb was painted, for a caller that draws on it.
	Thumb gfx.Rect
}

// Clicked reports whether this paint is delivering a click on the control.
func (result SwitchResult) Clicked() bool {
	return result.canvas != nil && !result.loading && result.canvas.Clicked(result.id)
}

// HitBounds makes an enclosing label or selection card activate this switch.
// The visual track keeps its normal position and size; zero bounds use the
// default enlarged target. The rect replaces the track's target rather than
// adding to it and must contain the track.
// UnpaintedSurface declares that the caller paints the track's fill, border,
// shadow and ring, as the page's engine does; Paint then draws the thumb, the
// control's own graphic, and its hit.
func (switchControl Switch) UnpaintedSurface() Switch {
	switchControl.unpaintedSurface = true
	return switchControl
}

// ThumbColor paints the thumb in color instead of the recipe's, so a caller
// that painted the track from the same look keeps them in step.
func (switchControl Switch) ThumbColor(color gfx.Color) Switch {
	switchControl.thumbColor, switchControl.hasThumbColor = color, true
	return switchControl
}

func (switchControl Switch) HitBounds(bounds gfx.Rect) Switch {
	switchControl.hitBounds = bounds
	return switchControl
}

// SwitchHitExtent is the width and height of the interaction region Paint
// declares around a switch. The padding is the fixed 12 by 8 logical pixels
// Paint adds, not scaled by density.
func SwitchHitExtent(theme gfx.Theme, small bool) (width, height float32) {
	width, height = SwitchExtent(theme, small)
	return width + 24, height + 16
}

// The measures of a switch, from Arco Design's, at the default density: the track is 24 high
// (16 small) with a 16 thumb (12) a gap of 4 (2) from its edges, a line switch has a 20 thumb (16)
// on a 6 line, and the text sits 26 from the thumb's side and 8 from the far one.
const (
	switchThumb        = 16
	switchThumbSmall   = 12
	switchLineThumb    = 20
	switchLineSmall    = 16
	switchLineHeight   = 6
	switchTextEdge     = 8
	switchTextOffset   = 26
	switchMinWidth     = 40
	switchMinWidthLine = 36
	switchMinSmall     = 28
)

// switchGeometry resolves the sizes of a switch: its track, its thumb and the gap between them.
func switchGeometry(canvas *gfx.Canvas, scale, fontSize float32, small bool, kind SwitchType, text string) (width, height, thumb, gap float32) {
	height = float32(24) * scale
	thumb = switchThumb * scale
	minWidth := float32(switchMinWidth)
	if small {
		height, thumb, minWidth = 16*scale, switchThumbSmall*scale, switchMinSmall
	}
	if kind == SwitchTypeLine {
		thumb = switchLineThumb * scale
		minWidth = switchMinWidthLine
		if small {
			thumb, minWidth = switchLineSmall*scale, switchMinSmall
		}
		gap = 0
	} else {
		gap = (height - thumb) / 2
	}
	width = minWidth * scale
	if text != "" && canvas != nil {
		width = max(width, (canvas.TextWidth(text, fontSize)+switchTextEdge+switchTextOffset)*scale)
	}
	return width, height, thumb, gap
}

// SwitchTrackExtent is the width and height of a switch's track at the theme's density: its
// kind's minimum, or wider where text, the one of the state the switch is in (empty for none),
// needs the room. canvas measures the text and may be nil when there is none.
func SwitchTrackExtent(canvas *gfx.Canvas, theme gfx.Theme, small bool, kind SwitchType, text string) (width, height float32) {
	width, height, _, _ = switchGeometry(canvas, theme.Metrics.ControlHeight/32, theme.Metrics.FontSizeS, small, kind, text)
	return width, height
}

// switchTrackRadius is the corner radius of the track.
func (switchControl *Switch) switchTrackRadius(height, scale float32) float32 {
	if switchControl.kind != SwitchTypeRound {
		return height / 2
	}
	if switchControl.size == SwitchSizeSmall {
		return 2 * scale
	}
	return 4 * scale
}

// PaintSwitchContent renders a laid-out switch in one pass. A themed
// control already has its track and thumb color from the enclosing frame.
// The low-level builder and the frame share the same painter and hit logic.
func PaintSwitchContent(canvas *gfx.Canvas, theme *gfx.Theme, bounds gfx.Rect, v *base.ControlView, loading bool, thumb gfx.Color) SwitchResult {
	control := BeginSwitch(canvas, *theme, v.ID, bounds, v.Flags&base.FlagChecked != 0)
	control.kind = v.SwitchKind
	control.checkedText, control.uncheckedText = v.SwitchTexts[0], v.SwitchTexts[1]
	control.checkedIcon, control.uncheckedIcon = v.SwitchIcons[0], v.SwitchIcons[1]
	if v.Exact {
		control.hitBounds = v.Rect
	}
	if v.HasHit {
		control.cursor = v.Hit.Cursor
	}
	if v.Flags&base.FlagThemed != 0 {
		control.unpaintedSurface, control.hasThumbColor, control.thumbColor = true, true, thumb
	}
	control.recipe = v.SwitchRecipe
	if v.Flags&base.FlagSmall != 0 {
		control.size = SwitchSizeSmall
	}
	control.invalid = v.Flags&base.FlagInvalid != 0
	if v.Label != "" {
		control.label = v.Label
	}
	control.disabled, control.loading = v.Disabled, loading
	return control.paint()
}

// Paint draws the switch and declares its enlarged desktop hit region.
func (switchControl Switch) Paint() SwitchResult {
	return switchControl.paint()
}

func (switchControl *Switch) paint() SwitchResult {
	result := SwitchResult{canvas: switchControl.canvas, id: switchControl.id, loading: switchControl.loading}
	if switchControl.canvas == nil {
		return result
	}
	canvas := switchControl.canvas
	scale := switchControl.theme.Metrics.ControlHeight / 32
	text := switchControl.uncheckedText
	if switchControl.checked {
		text = switchControl.checkedText
	}
	width, height, thumbSize, gap := switchGeometry(canvas, scale, switchControl.theme.Metrics.FontSizeS, switchControl.size == SwitchSizeSmall, switchControl.kind, text)
	if switchControl.bounds.Width <= 0 {
		switchControl.bounds.Width = width
	}
	if switchControl.bounds.Height <= 0 {
		switchControl.bounds.Height = height
	}
	if switchControl.bounds.Height != height {
		// A switch given its own height keeps the proportions of its size.
		thumbSize *= switchControl.bounds.Height / height
		gap *= switchControl.bounds.Height / height
	}
	bounds := switchControl.bounds
	busy := switchControl.disabled || switchControl.loading

	// checked is the destination; progress is how far the thumb has travelled
	// toward it. Without a frame clock progress is exactly 0 or 1.
	target := float32(0)
	if switchControl.checked {
		target = 1
	}
	progress := canvas.Animate(switchControl.id, switchSlotChecked, target, style.MotionFor(&switchControl.theme, style.SwitchMotion))

	state := gfx.State{FocusVisible: switchControl.focused, Invalid: switchControl.invalid, Disabled: busy}
	look := switchRecipe(&switchControl.theme, state, progress)
	if switchControl.recipe != nil {
		look = switchControl.recipe(switchControl.theme, state, progress)
	}
	radius := switchControl.switchTrackRadius(bounds.Height, scale)
	track := bounds
	if switchControl.kind == SwitchTypeLine {
		track = gfx.Rect{X: bounds.X, Y: bounds.Y + (bounds.Height-switchLineHeight*scale)/2, Width: bounds.Width, Height: switchLineHeight * scale}
		radius = track.Height / 2
	}
	if !switchControl.unpaintedSurface || switchControl.kind == SwitchTypeLine {
		// A line switch is not the element's surface, so its line is always the control's.
		if look.RingWidth > 0 && switchControl.kind != SwitchTypeLine {
			canvas.Rounded(expand(track, look.RingWidth), radius+look.RingWidth, look.Ring)
		}
		canvas.Rounded(track, radius, look.Track)
	}

	thumbColor := look.Thumb
	if switchControl.hasThumbColor {
		thumbColor = switchControl.thumbColor
	}
	travelFrom, travelTo := bounds.X+gap, bounds.X+bounds.Width-thumbSize-gap
	thumb := gfx.Rect{
		X: gfx.Lerp(travelFrom, travelTo, progress), Y: bounds.Y + (bounds.Height-thumbSize)/2,
		Width: thumbSize, Height: thumbSize,
	}
	result.Thumb = thumb
	thumbRadius := thumbSize / 2
	switch switchControl.kind {
	case SwitchTypeRound:
		thumbRadius = switchControl.switchTrackRadius(bounds.Height, scale) / 2
	}

	// The text lives in the track and slides out as the thumb slides over it.
	if switchControl.checkedText != "" || switchControl.uncheckedText != "" {
		switchControl.paintText(canvas, bounds, radius, progress, busy, scale)
	}
	if switchControl.kind == SwitchTypeLine {
		// The line thumb stands above its line, lifted by a soft shadow.
		canvas.Shadow(thumb, thumbRadius, gfx.ShadowStyle{OffsetY: 1, Blur: 3}, gfx.Color{Alpha: 0.30})
		if look.RingWidth > 0 {
			canvas.Rounded(expand(thumb, look.RingWidth), thumbRadius+look.RingWidth, look.Ring)
		}
	}
	canvas.Rounded(thumb, thumbRadius, thumbColor)
	switchControl.paintThumbMark(canvas, thumb, progress, busy, scale)

	if !switchControl.id.IsZero() {
		hitBounds := gfx.Rect{
			X: bounds.X - 12, Y: bounds.Y - 8,
			Width: bounds.Width + 24, Height: bounds.Height + 16,
		}
		if switchControl.hitBounds.Width > 0 && switchControl.hitBounds.Height > 0 {
			hitBounds = switchControl.hitBounds
		}
		canvas.HitWithOptions(switchControl.id, hitBounds, switchControl.label, gfx.HitOptions{
			Role: gfx.RoleSwitch, Cursor: switchControl.cursor, Disabled: switchControl.disabled, SkipTab: switchControl.loading,
			Checked: switchControl.checked, Invalid: switchControl.invalid,
		})
	}
	return result
}

// paintText draws the text of the state the switch is in, sliding it in from one side and the
// other out as the thumb travels: the on text from the left, the off text toward the right.
func (switchControl *Switch) paintText(canvas *gfx.Canvas, bounds gfx.Rect, radius, progress float32, busy bool, scale float32) {
	size := switchControl.theme.Metrics.FontSizeS
	on, off := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	if switchControl.loading && !switchControl.disabled {
		on = switchControl.theme.Primary.Mix(gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, 0.8)
	}
	line := bounds.Height
	canvas.ClipRounded(bounds, radius)
	defer canvas.Unclip()
	if progress > 0.001 && switchControl.checkedText != "" {
		x := gfx.Lerp(-bounds.Width, switchTextEdge*scale, progress)
		canvas.Label(switchControl.checkedText, gfx.Rect{X: bounds.X + x, Y: bounds.Y, Width: bounds.Width, Height: line},
			gfx.TextStyle{Size: size, Color: on})
	}
	if progress < 0.999 && switchControl.uncheckedText != "" {
		x := gfx.Lerp(switchTextOffset*scale, bounds.Width, progress)
		canvas.Label(switchControl.uncheckedText, gfx.Rect{X: bounds.X + x, Y: bounds.Y, Width: max(bounds.Width-x, 0), Height: line},
			gfx.TextStyle{Size: size, Color: off})
	}
}

// paintThumbMark draws what the thumb carries: the spinner while it is loading, else the icon of
// the state it is in, in the primary color when on and a pale gray when off.
func (switchControl *Switch) paintThumbMark(canvas *gfx.Canvas, thumb gfx.Rect, progress float32, busy bool, scale float32) {
	icon := switchControl.uncheckedIcon
	if switchControl.checked {
		icon = switchControl.checkedIcon
	}
	hasIcon := icon.HasContent()
	if !hasIcon && !switchControl.loading {
		return
	}
	theme := &switchControl.theme
	color := theme.Input.Mix(theme.Primary, progress)
	switch {
	case switchControl.disabled:
		color = theme.Muted.Mix(theme.Primary.Mix(theme.Background, 0.55), progress)
	case switchControl.loading:
		color = theme.Input.Mix(theme.Primary.Mix(theme.Background, 0.55), progress)
	}
	size := 12 * scale
	if switchControl.size == SwitchSizeSmall && switchControl.kind != SwitchTypeLine {
		size = 8 * scale
	}
	box := gfx.Rect{X: thumb.X + (thumb.Width-size)/2, Y: thumb.Y + (thumb.Height-size)/2, Width: size, Height: size}
	if switchControl.loading {
		phase := SpinnerPhase(0)
		if !canvas.ReduceMotion() {
			phase = SpinnerPhase(canvas.Now() / switchSpinnerStep % 8)
			canvas.RequestFrameIn(switchSpinnerStep)
		}
		spinner := *theme
		spinner.Foreground = color
		PaintSpinner(canvas, spinner, box, phase)
		return
	}
	canvas.DrawIcon(icon, box, color)
}

// switchSpinnerStep is how long the loading spinner holds each of its eight spokes.
const switchSpinnerStep = 100 * time.Millisecond

// SwitchLook is the look of a switch in one state and at one point of its travel.

// SwitchRecipe resolves the look of a switch. progress is how far the thumb has travelled
// toward on, 0 to 1 (see gfx.Canvas.Animate), which the track and the thumb colors follow.
// FocusVisible, Invalid and Disabled of state are read; whether the switch is on is the
// progress, not state.Checked, so a switch that is changing is drawn between its looks.
func SwitchRecipe(theme gfx.Theme, state gfx.State, progress float32) SwitchLook {
	return switchRecipe(&theme, state, progress)
}

// switchRecipe is the recipe for a theme that is not to be copied: the controls paint every frame,
// and a Theme is large.
//
// The colors are Arco Design's: a gray track that turns primary as the thumb travels, a white thumb
// in both themes, a pale tint of each when disabled in place of a faded one, and for the keyboard a
// 2 unit ring, gray for an off switch and a pale primary for an on one.
func switchRecipe(theme *gfx.Theme, state gfx.State, progress float32) SwitchLook {
	trackOff := theme.Input.Mix(theme.Foreground, 0.16)
	if isDark(theme) {
		trackOff = theme.Background.Mix(theme.Foreground, 0.28)
	}
	trackOn := theme.Primary
	if state.Disabled {
		trackOff = theme.Muted
		trackOn = theme.Primary.Mix(theme.Background, 0.55)
	}
	look := SwitchLook{
		Track: trackOff.Mix(trackOn, progress),
		Thumb: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	switch {
	case state.Invalid:
		look.Ring = invalidRing(theme)
		look.RingWidth = theme.Metrics.FocusRing()
	case state.FocusVisible && !state.Disabled:
		off := scaledAlpha(theme.MutedForeground, 0.6)
		on := scaledAlpha(theme.Primary, 0.4)
		look.Ring = off.Mix(on, progress)
		look.RingWidth = 2
	}
	return look
}
func SwitchExtent(theme gfx.Theme, on bool) (width, height float32) {
	return base.SwitchExtent(theme, on)
}
