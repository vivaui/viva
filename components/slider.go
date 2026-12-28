package components

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// SliderThumbValue is one stable thumb in a range slider. Keep IDs and order
// stable; each enabled thumb becomes its own focusable hit.
type SliderThumbValue struct {
	ID        gfx.ID
	Label     string
	ValueText string
	Value     float32
	Disabled  bool
}

// SliderGeometry describes the common geometry painted for one slider. Thumb
// is the first thumb for single-value convenience; ThumbCount reports all
// thumbs available through ThumbBounds.
type SliderGeometry struct {
	Bounds     gfx.Rect
	Track      gfx.Rect
	Active     gfx.Rect
	Thumb      gfx.Rect
	Value      float32
	ThumbCount int
}

// Slider paints a horizontal or vertical scalar control. Values remain
// application state: the application turns a pointer coordinate into a value
// with ValueAt (the pointer events of the held thumb carry it, with capture while
// it is dragged) and a key into one with SliderKeyDown, and passes the result back.
type Slider struct {
	marks     []SliderMark
	look      SliderStyle
	canvas    *gfx.Canvas
	theme     gfx.Theme
	id        gfx.ID
	bounds    gfx.Rect
	minimum   float32
	maximum   float32
	value     float32
	valueText string
	thumbs    []SliderThumbValue
	step      float32
	vertical  bool
	disabled  bool
}

// SliderStyle overrides the track and thumb of a Slider.
type SliderStyle = style.SliderStyle

// Style sets the sizes and colors used by Paint, and the travel used by
// ThumbBounds and ValueAt. A nil style keeps the theme's defaults.
func (slider Slider) Style(look *SliderStyle) Slider {
	if look == nil {
		slider.look = SliderStyle{}
	} else {
		slider.look = *look
	}
	return slider
}

// SliderMark is a value marked on the track, with a word under it when it has a label.
type SliderMark = base.SliderMark

// Marks puts a dot on the track at each mark's value and its label under the track.
// The labels hang below bounds, so the caller leaves room for them.
func (slider Slider) Marks(marks []SliderMark) Slider {
	slider.marks = marks
	return slider
}

// BeginSlider starts a single-thumb 0..100 slider declaration.
func BeginSlider(canvas *gfx.Canvas, theme gfx.Theme, id gfx.ID, bounds gfx.Rect, value float32) Slider {
	return Slider{canvas: canvas, theme: theme, id: id, bounds: bounds, maximum: 100, value: value}
}

// BeginRangeSlider starts a multi-thumb 0..100 slider declaration without
// copying thumbs. The caller must keep the slice stable for the paint pass.
func BeginRangeSlider(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, thumbs []SliderThumbValue) Slider {
	return Slider{canvas: canvas, theme: theme, bounds: bounds, maximum: 100, thumbs: thumbs}
}

// Range sets the inclusive scalar range. Invalid or reversed ranges collapse
// to minimum rather than introducing undefined paint geometry.
func (slider Slider) Range(minimum, maximum float32) Slider {
	slider.minimum = minimum
	slider.maximum = maximum
	return slider
}

// Step snaps both painted and coordinate-derived values to a positive step.
func (slider Slider) Step(step float32) Slider {
	if step > 0 {
		slider.step = step
	}
	return slider
}

// ValueText supplies caller-formatted accessibility value text without
// formatting or allocating in the paint path.
func (slider Slider) ValueText(value string) Slider {
	slider.valueText = value
	return slider
}

// Vertical maps minimum to the bottom and maximum to the top.
func (slider Slider) Vertical() Slider {
	slider.vertical = true
	return slider
}

// Disabled renders and routes the slider as inert.
func (slider Slider) Disabled() Slider {
	slider.disabled = true
	return slider
}

// ThumbCount returns the stable number of painted thumbs.
func (slider Slider) ThumbCount() int {
	if len(slider.thumbs) > 0 {
		return len(slider.thumbs)
	}
	return 1
}

// ThumbBounds returns one thumb's geometry without painting.
func (slider Slider) ThumbBounds(index int) gfx.Rect {
	if index < 0 || index >= slider.ThumbCount() {
		return gfx.Rect{}
	}
	value, _, _ := slider.thumb(index)
	return slider.thumbBounds(value)
}

// ValueAt maps a caller-supplied logical coordinate to the slider range. The
// coordinate is x for horizontal and y for vertical sliders.
func (slider Slider) ValueAt(position float32) float32 {
	origin, extent := slider.travel()
	if slider.maximum <= slider.minimum {
		return slider.minimum
	}
	if extent <= 0 {
		// A pointer cannot choose a new value when the thumb fills the track.
		// A multi-thumb slider has no single current value to return.
		if len(slider.thumbs) == 0 {
			return slider.snap(slider.value)
		}
		return slider.minimum
	}
	fraction := (position - origin) / extent
	if slider.vertical {
		fraction = 1 - fraction
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	return slider.snap(slider.minimum + fraction*(slider.maximum-slider.minimum))
}

// Paint draws the track, selected range, thumbs, and stable hit regions.
func (slider Slider) Paint(label string) SliderGeometry {
	if slider.canvas == nil || (!slider.vertical && slider.bounds.Width <= 0) {
		return SliderGeometry{}
	}
	geometry := slider.geometry()
	trackColor := ProgressTrackColor(slider.theme)
	activeColor := slider.theme.Primary
	if slider.disabled {
		trackColor = slider.theme.Muted
		activeColor = ProgressTrackColor(slider.theme)
	} else {
		if slider.look.TrackColor != (gfx.Color{}) {
			trackColor = slider.look.TrackColor
		}
		if slider.look.ActiveColor != (gfx.Color{}) {
			activeColor = slider.look.ActiveColor
		}
	}
	slider.canvas.Rounded(geometry.Track, geometry.Track.Height/2, trackColor)
	activeRadius := geometry.Active.Height / 2
	if slider.vertical {
		activeRadius = geometry.Active.Width / 2
	}
	slider.canvas.Rounded(geometry.Active, activeRadius, activeColor)
	slider.paintMarks(geometry, trackColor, activeColor)

	for index := 0; index < slider.ThumbCount(); index++ {
		_, id, thumbDisabled := slider.thumb(index)
		thumb := slider.ThumbBounds(index)
		enabled := !slider.disabled && !thumbDisabled && !id.IsZero()
		hovered := enabled && slider.canvas.Hovered() == id
		focused := enabled && slider.canvas.FocusVisible() == id
		pressed := enabled && slider.canvas.Pressed() == id
		// The thumb grows by two under the pointer or while held, with a pop that
		// passes its size, and lifts on a shadow as it does.
		swell := float32(0)
		if hovered || pressed {
			swell = 1
		}
		if !id.IsZero() {
			swell = slider.canvas.Animate(id, sliderThumbSlot, swell, style.MotionFor(&slider.theme, style.CheckboxMotion))
		}
		shown := expand(thumb, swell)
		if focused {
			ring := slider.theme.Primary
			ring.Alpha = 0.35
			slider.canvas.Rounded(expand(shown, 2), shown.Height/2+2, ring)
		}
		thumbBorder := slider.theme.Primary
		thumbFill := slider.theme.Background
		if isDark(&slider.theme) {
			thumbFill = slider.theme.Background.Mix(slider.theme.Foreground, 0.10)
		}
		if slider.disabled || thumbDisabled {
			thumbBorder = ProgressTrackColor(slider.theme)
		} else {
			if slider.look.ThumbColor != (gfx.Color{}) {
				thumbFill = slider.look.ThumbColor
			}
			if slider.look.ThumbBorder != (gfx.Color{}) {
				thumbBorder = slider.look.ThumbBorder
			}
		}
		if swell > 0 {
			slider.canvas.Shadow(shown, shown.Height/2, gfx.ShadowStyle{OffsetY: 2, Blur: 6}, gfx.Color{Alpha: 0.18 * min(swell, 1)})
		}
		paintBorderedWidth(slider.canvas, slider.theme, shown, shown.Height/2, 2, thumbBorder, thumbFill)
		if !id.IsZero() {
			hitLabel := label
			if len(slider.thumbs) > 0 && slider.thumbs[index].Label != "" {
				hitLabel = slider.thumbs[index].Label
			}
			hit := expand(thumb, 6)
			if len(slider.thumbs) == 0 {
				hit = geometry.Bounds
			}
			slider.canvas.HitWithOptions(id, hit, hitLabel, gfx.HitOptions{
				Role: gfx.RoleSlider, Value: slider.semanticValue(index),
				Disabled: slider.disabled || thumbDisabled,
				Range:    slider.semanticRange(index),
			})
		}
	}
	return geometry
}

// sliderThumbSlot is the slot of a slider thumb's swell among those of its hit ID.
const sliderThumbSlot = 14

// paintMarks draws a dot on the track at each mark, light over the filled part and dark
// over the rest, and the labels of the marks under the track.
func (slider Slider) paintMarks(geometry SliderGeometry, trackColor, activeColor gfx.Color) {
	if len(slider.marks) == 0 {
		return
	}
	origin, extent := slider.travel()
	_, end := slider.activeFractions()
	// A mark is an 8 across ring on the road: the road's color before the bar reaches it and the
	// bar's after, with the page's own color inside.
	const dot = float32(8)
	rest := slider.theme.MutedForeground
	if slider.disabled {
		rest.Alpha *= 0.50
	}
	inside := slider.theme.Background
	for _, mark := range slider.marks {
		fraction := slider.fraction(mark.Value)
		ring := trackColor
		if fraction <= end {
			ring = activeColor
		}
		if slider.vertical {
			y := origin + extent*(1-fraction)
			paintBorderedWidth(slider.canvas, slider.theme, gfx.Rect{X: geometry.Track.X + (geometry.Track.Width-dot)/2, Y: y - dot/2, Width: dot, Height: dot}, dot/2, 2, ring, inside)
			continue
		}
		x := origin + extent*fraction
		paintBorderedWidth(slider.canvas, slider.theme, gfx.Rect{X: x - dot/2, Y: geometry.Track.Y + (geometry.Track.Height-dot)/2, Width: dot, Height: dot}, dot/2, 2, ring, inside)
		if mark.Label != "" {
			text := gfx.TextStyle{Size: slider.theme.Metrics.FontSizeS, Weight: gfx.WeightRegular, Color: rest}
			width := slider.canvas.TextWidthStyle(mark.Label, text)
			label := gfx.Rect{X: x - width/2, Y: geometry.Bounds.Bottom() + 2, Width: max(96, width), Height: text.Size + 6}
			slider.canvas.LabelAligned(mark.Label, label, text, gfx.AlignLeft)
		}
	}
}

func (slider Slider) geometry() SliderGeometry {
	bounds := slider.resolvedBounds()
	track := slider.trackBounds()
	start, end := slider.activeFractions()
	origin, extent := slider.travel()
	// The range runs between the thumbs' centers, and out to the groove's own end
	// where a thumb rests at the minimum or maximum.
	low, high := origin+extent*start, origin+extent*end
	active := track
	if slider.vertical {
		top, bottom := origin+extent*(1-end), origin+extent*(1-start)
		if end >= 1 {
			top = track.Y
		}
		if start <= 0 {
			bottom = track.Y + track.Height
		}
		active.Y, active.Height = top, bottom-top
	} else {
		if start <= 0 {
			low = track.X
		}
		if end >= 1 {
			high = track.X + track.Width
		}
		active.X, active.Width = low, high-low
	}
	value, _, _ := slider.thumb(0)
	return SliderGeometry{
		Bounds: bounds, Track: track, Active: active,
		Thumb: slider.thumbBounds(value), Value: value, ThumbCount: slider.ThumbCount(),
	}
}

func (slider Slider) resolvedBounds() gfx.Rect {
	bounds := slider.bounds
	if slider.vertical {
		if bounds.Height <= 0 {
			bounds.Height = 160
		}
		if bounds.Width <= 0 {
			bounds.Width = slider.look.Thickness()
		}
		return bounds
	}
	if bounds.Height <= 0 {
		bounds.Height = slider.look.Thickness()
	}
	return bounds
}

// sliderThumb is the diameter of a slider's thumb at rest (style.SliderThumbExtent), and sliderTrack
// the thickness of the road it rides.
const (
	sliderThumb = float32(style.SliderThumbExtent)
	sliderTrack = float32(2)
)

// trackBounds is the groove: the slider's whole length, as Vega's w-full track.
func (slider Slider) trackBounds() gfx.Rect {
	bounds := slider.resolvedBounds()
	thickness := sliderTrack
	if slider.look.TrackHeight > 0 {
		thickness = slider.look.TrackHeight
	}
	if slider.vertical {
		return gfx.Rect{X: bounds.X + (bounds.Width-thickness)/2, Y: bounds.Y, Width: thickness, Height: bounds.Height}
	}
	return gfx.Rect{X: bounds.X, Y: bounds.Y + (bounds.Height-thickness)/2, Width: bounds.Width, Height: thickness}
}

func (slider Slider) thumbSize() float32 {
	size := slider.look.ThumbSize
	if size <= 0 {
		size = sliderThumb
	}
	bounds := slider.resolvedBounds()
	if slider.vertical {
		return min(size, bounds.Height)
	}
	return min(size, max(0, bounds.Width))
}

// travel is the stretch of the slider's axis the thumb's center moves over: the
// groove less half a thumb at each end, so the thumb at the minimum or maximum
// sits inside the groove (Base UI's thumbAlignment="edge"). It is x and width
// for a horizontal slider, y and height for a vertical one.
func (slider Slider) travel() (origin, extent float32) {
	bounds := slider.resolvedBounds()
	size := slider.thumbSize()
	if slider.vertical {
		return bounds.Y + size/2, max(bounds.Height-size, 0)
	}
	return bounds.X + size/2, max(bounds.Width-size, 0)
}

func (slider Slider) thumbBounds(value float32) gfx.Rect {
	track := slider.trackBounds()
	origin, extent := slider.travel()
	fraction := slider.fraction(value)
	size := slider.thumbSize()
	if slider.vertical {
		return gfx.Rect{X: track.X + (track.Width-size)/2, Y: origin + extent*(1-fraction) - size/2, Width: size, Height: size}
	}
	return gfx.Rect{X: origin + extent*fraction - size/2, Y: track.Y + (track.Height-size)/2, Width: size, Height: size}
}

func (slider Slider) activeFractions() (float32, float32) {
	if len(slider.thumbs) == 0 {
		return 0, slider.fraction(slider.snap(slider.value))
	}
	minimum := float32(1)
	maximum := float32(0)
	for index := range slider.thumbs {
		fraction := slider.fraction(slider.snap(slider.thumbs[index].Value))
		if fraction < minimum {
			minimum = fraction
		}
		if fraction > maximum {
			maximum = fraction
		}
	}
	return minimum, maximum
}

func (slider Slider) thumb(index int) (float32, gfx.ID, bool) {
	if len(slider.thumbs) == 0 {
		return slider.snap(slider.value), slider.id, false
	}
	thumb := slider.thumbs[index]
	return slider.snap(thumb.Value), thumb.ID, thumb.Disabled
}

func (slider Slider) semanticValue(index int) string {
	if len(slider.thumbs) == 0 {
		return slider.valueText
	}
	return slider.thumbs[index].ValueText
}

// semanticRange is the number a thumb reports to assistive technology. A
// slider with no step moves by one unit when the keyboard moves it.
func (slider Slider) semanticRange(index int) gfx.ValueRange {
	value, _, _ := slider.thumb(index)
	step := slider.step
	if step <= 0 {
		step = 1
	}
	return gfx.ValueRange{Now: float64(value), Min: float64(slider.minimum), Max: float64(slider.maximum), Step: float64(step), Set: true}
}

func (slider Slider) fraction(value float32) float32 {
	if slider.maximum <= slider.minimum {
		return 0
	}
	fraction := (value - slider.minimum) / (slider.maximum - slider.minimum)
	if fraction < 0 {
		return 0
	}
	if fraction > 1 {
		return 1
	}
	return fraction
}

func (slider Slider) snap(value float32) float32 {
	return snapSliderValue(value, slider.minimum, slider.maximum, slider.step)
}

// snapSliderValue clamps value to minimum..maximum and rounds it to the nearest
// multiple of step from minimum; a zero step leaves it continuous.
func snapSliderValue(value, minimum, maximum, step float32) float32 {
	if maximum <= minimum {
		return minimum
	}
	if value < minimum {
		value = minimum
	}
	if value > maximum {
		value = maximum
	}
	if step > 0 {
		steps := (value - minimum) / step
		index := int(steps + 0.5)
		value = minimum + float32(index)*step
		if value > maximum {
			value = maximum
		}
	}
	return value
}

// SliderKeyDownLarge is SliderKeyDown with Base UI's configurable largeStep: the
// number of value units Shift+arrow and PageUp/PageDown move, not a number of
// steps. Base UI's default is 10, which SliderKeyDown uses, so a step of 5
// moves 10 units (two steps) rather than 50. A non-positive largeStep also uses
// 10. The result is snapped to step, so a large step that is not a multiple of
// step lands on the nearest one.
func SliderKeyDownLarge(value, minimum, maximum, step, largeStep float32, direction Direction, key gfx.Key, modifiers gfx.Modifiers) (float32, bool) {
	unit := step
	if unit <= 0 {
		unit = 1
	}
	if largeStep <= 0 {
		largeStep = 10
	}
	jump := unit
	if modifiers&gfx.ModifierShift != 0 {
		jump = largeStep
	}
	var next float32
	switch key {
	case gfx.KeyRight, gfx.KeyLeft:
		forward := key == gfx.KeyRight
		if direction.IsRTL() {
			forward = !forward
		}
		next = value - jump
		if forward {
			next = value + jump
		}
	case gfx.KeyUp:
		next = value + jump
	case gfx.KeyDown:
		next = value - jump
	case gfx.KeyPageUp:
		next = value + largeStep
	case gfx.KeyPageDown:
		next = value - largeStep
	case gfx.KeyHome:
		next = minimum
	case gfx.KeyEnd:
		next = maximum
	default:
		return value, false
	}
	return snapSliderValue(next, minimum, maximum, step), true
}

// RangeSliderKeyDown applies Base UI's range-slider keyboard rules to one thumb
// in a sorted values slice and reports whether it changed any value. Arrows move
// by step, Shift+arrow and PageUp/PageDown by largeStep, and Home/End go to the
// ends of the thumb's own range. Thumbs keep minSteps*step apart: moving a thumb
// pushes its neighbours, while Home and End stop at the neighbour as Base UI's
// range thumb does.
func RangeSliderKeyDown(values []float32, index int, minimum, maximum, step, largeStep float32, minSteps int, direction Direction, key gfx.Key, modifiers gfx.Modifiers) bool {
	if index < 0 || index >= len(values) {
		return false
	}
	if minSteps < 0 {
		minSteps = 0
	}
	if largeStep <= 0 {
		largeStep = 10
	}
	gap := step * float32(minSteps)
	if step <= 0 {
		gap = 0
	}
	current := values[index]
	target, handled := SliderKeyDownLarge(current, minimum, maximum, step, largeStep, direction, key, modifiers)
	if !handled {
		return false
	}
	if key == gfx.KeyHome || key == gfx.KeyEnd {
		if index > 0 && target < values[index-1]+gap {
			target = values[index-1] + gap
		}
		if index < len(values)-1 && target > values[index+1]-gap {
			target = values[index+1] - gap
		}
		target = max(min(target, maximum), minimum)
		if target == current {
			return false
		}
		values[index] = target
		return true
	}
	// A push has to leave room for every thumb on the side it moves toward.
	target = min(max(target, minimum+gap*float32(index)), maximum-gap*float32(len(values)-1-index))
	if target > current {
		for at := index + 1; at < len(values); at++ {
			required := target + gap*float32(at-index)
			if values[at] < required {
				values[at] = required
			}
		}
	} else if target < current {
		for at := index - 1; at >= 0; at-- {
			required := target - gap*float32(index-at)
			if values[at] > required {
				values[at] = required
			}
		}
	}
	if target == current && values[index] == current {
		// Neighbours may still have moved, but a key that does not move this
		// thumb is not a change when the slice was already ordered.
		return false
	}
	values[index] = target
	return true
}
func SliderKeyDown(value, minimum, maximum, step float32, direction Direction, key gfx.Key, modifiers gfx.Modifiers) (float32, bool) {
	return base.SliderKeyDown(value, minimum, maximum, step, base.WritingDirection(direction), key, modifiers)
}
