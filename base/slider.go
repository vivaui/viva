package base

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// A slider fills its column and takes sliderLength in a row unless given a width.
const (
	sliderLength    = 160
	sliderDefaultTo = 100
)

// SliderState is the value of one Slider, kept in the application's state. The value
// is Value, in the range the Slider is declared with (0 to 100 unless Range says
// otherwise) and snapped to its Step; set it before the first frame, and a drag, a click
// on the track, an arrow key or a change of range keeps it inside. The rest is
// bookkeeping.
type SliderState struct {
	Value float32

	ID       gfx.ID
	min, max float32 // the range as of the last declaration, for Key
	step     float32
	area     Rect // where the slider was in the last layout, for the pointer
	dragging bool
	grab     float32 // how far from the thumb's middle a drag took hold of it
	off      bool    // the slider was declared Disabled
	moved    bool    // Key changed the value and no declaration has reported it yet
	Text     string  // Value as accessibility text, formatted when it changes
	textOf   float32
	route    *sliderRoute
}

// Fraction is how far along its range the value is, 0 to 1: where a slider the caller draws
// puts its thumb.
func (s *SliderState) Fraction() float32 {
	if s.max <= s.min {
		return 0
	}
	return min(max((s.Value-s.min)/(s.max-s.min), 0), 1)
}

// Dragging reports whether the thumb is being dragged.
func (s *SliderState) Dragging() bool { return s.dragging }

// fit keeps a value inside the range and on a multiple of the step from its start.
func (s *SliderState) fit(Value float32) float32 {
	if s.max <= s.min {
		return s.min
	}
	Value = min(max(Value, s.min), s.max)
	if s.step > 0 {
		Value = min(s.min+float32(int((Value-s.min)/s.step+0.5))*s.step, s.max)
	}
	return Value
}

// valueText is Value as the text a screen reader announces, formatted only when the
// value has changed. It is a ui bridge, not application API.
func (s *SliderState) ValueText() string {
	if s.Text == "" || s.textOf != s.Value {
		s.Text, s.textOf = strconv.FormatFloat(float64(s.Value), 'f', -1, 32), s.Value
	}
	return s.Text
}

type SliderDecl struct {
	marks   []SliderMark
	Style   *style.SliderStyle
	state   *SliderState
	settled bool // the pointer and the range have been dealt with in this frame
	changed bool // the user changed the value in this frame
}

// Slider adds a control that picks a number: a track with a filled part and a thumb,
// 16 across, as wide as its container in a Column and 160 wide in a Row unless given a
// Width (Vertical makes it a tall one). The value is state.Value, 0 to 100 unless
// Range says otherwise, and Step snaps it. The pointer is captured while the thumb is
// dragged, a click on the track takes the thumb there, and with the keyboard
// SliderState.Key moves it. Label names it for a screen reader, which also hears the
// value. Disabled(true) makes it inert and dimmed. Changed reports a change the user
// made, once:
//
//	if f.Slider(volumeID, &m.volume).Range(0, 1).Step(0.05).Label("Volume").Changed() {
//		m.player.SetVolume(m.volume.Value)
//	}
func (f *Frame) Slider(ID gfx.ID, state *SliderState) Box {
	b := f.SliderBase(ID, state)
	f.Nodes[b.i].Flags |= flagThemed
	return b
}

// SliderBase adds a slider without a look: the value, the pointer capture, the click on
// the track, the keyboard (SliderState.Key), the range and the step, and the slider it is
// to a screen reader, with no track or thumb painted. They are the caller's, drawn with
// Draw; State.Fraction says how far along the range the value is, and the thumb is
// 12 across (style.SliderThumbExtent) in a slider 16 thick, for the pointer to take it where it is drawn. Range, Step,
// Label, Vertical, Disabled and Changed work as on Slider.
//
//	f.SliderBase(id, &m.volume).Height(16).Draw(func(d *ui.DrawContext) {
//		x := d.Rect.X + 6 + m.volume.Fraction()*(d.Rect.Width-12)
//		d.Canvas.Rounded(d.Rect, 3, trackColor)
//		d.Canvas.Rounded(Rect{X: x - 6, Y: d.Rect.Y + 2, Width: 12, Height: 12}, 6, thumbColor)
//	})
func (f *Frame) SliderBase(ID gfx.ID, state *SliderState) Box {
	b := f.Box(kindSlider)
	n := &f.Nodes[b.i]
	n.ID = ID
	n.Aux = int32(len(WidgetsOf(f).sliders))
	WidgetsOf(f).sliders = append(WidgetsOf(f).sliders, SliderDecl{state: state})
	state.ID, state.min, state.max, state.step = ID, 0, sliderDefaultTo, 0
	return b
}

// SliderMark is a value of a Slider's range that is marked on its track, with a word
// under it when Label is not empty.
type SliderMark struct {
	Value float32
	Label string
}

// markLabelRoom is the height a Slider gets below its track when a mark has a label.
const markLabelRoom = 22

// Marks puts a dot on the track of a Slider at each value of marks, and the word of a
// mark under it, for a range whose values mean something ("Low", "High", the stops of
// a step). A horizontal Slider with a labeled mark is taller by the room the words
// take; a vertical one is marked with dots only. Keep the slice in the model: a slice
// made in each paint allocates in each paint.
//
//	ui.Slider(&m.quality).Range(0, 100).Step(25).Marks(m.marks)
func (b Box) Marks(marks []SliderMark) Box {
	if n := b.N(); n.Kind == kindSlider {
		WidgetsOf(b.f).sliders[n.Aux].marks = marks
	}
	return b
}

// SliderStyle sets the track and thumb sizes and colors of a Slider. Marks and
// their labels follow the thumb's travel. Keep the style in the model, as for Marks.
func (b Box) SliderStyle(look *style.SliderStyle) Box {
	if n := b.N(); n.Kind == kindSlider {
		WidgetsOf(b.f).sliders[n.Aux].Style = look
	}
	return b
}

// hasMarkLabels reports whether any mark has a word.
func hasMarkLabels(marks []SliderMark) bool {
	for _, mark := range marks {
		if mark.Label != "" {
			return true
		}
	}
	return false
}

// Range sets the least and the greatest value of a Slider.
func (b Box) Range(least, greatest float32) Box {
	if n := b.N(); n.Kind == kindSlider {
		s := WidgetsOf(b.f).sliders[n.Aux].state
		s.min, s.max = least, max(greatest, least)
	}
	return b
}

// Step makes a Slider take only multiples of step above its least value.
func (b Box) Step(step float32) Box {
	if n := b.N(); n.Kind == kindSlider {
		WidgetsOf(b.f).sliders[n.Aux].state.step = max(step, 0)
	}
	return b
}

// Changed reports whether the user changed the Slider's value in this paint, by
// dragging, clicking its track or a key; call it last in the chain, after Range, Step
// and Disabled. On a control bound to a value (as a Screen's are: a Checkbox, Switch,
// Choice, Tabs, Select or Field) it reports that this paint wrote a new value into it,
// or for a Field that its text was edited since it was last declared.
func (b Box) Changed() bool {
	n := b.N()
	if n.Ext != 0 && b.f.Exts[n.Ext].bind != 0 {
		return b.f.settleFn(b.f, b.i).changed
	}
	if n.Kind != kindSlider {
		return false
	}
	b.f.SettleSlider(n)
	return WidgetsOf(b.f).sliders[n.Aux].changed
}

func (f *Frame) MeasureSlider(n *Node) {
	d := &WidgetsOf(f).sliders[n.Aux]
	thickness := d.Style.Thickness()
	if n.Natural > 0 {
		n.Pref = [2]float32{thickness, sliderLength}
	} else {
		n.Pref = [2]float32{sliderLength, thickness}
		if hasMarkLabels(d.marks) {
			n.Pref[1] += markLabelRoom
		}
	}
}

// settleSlider takes the pointer event this paint delivers, once a frame, and keeps
// the value inside its range. It runs when Changed asks, so the caller sees the new
// value at once, or else when the slider is painted.
func (f *Frame) SettleSlider(n *Node) {
	d := &WidgetsOf(f).sliders[n.Aux]
	s := d.state
	s.off = f.Disabled(n)
	if s.off {
		s.dragging = false
	}
	if d.settled {
		return
	}
	d.settled = true
	before := s.Value
	s.Value = s.fit(s.Value)
	d.changed = s.moved
	s.moved = false
	if f.Surface == nil {
		return
	}
	if s.off {
		s.dragging = false
		return
	}
	if _, ok := f.Surface.PointerOn(n.ID); !ok {
		return
	}
	if SliderPointer != nil {
		SliderPointer(f, n, s)
	}
	if s.Value != before {
		d.changed = true
	}
}

// Key moves a focused slider with Base UI's pattern: arrows move by one Step (or a
// hundredth of the range without one), Shift+arrow and PageUp/PageDown by a large step
// of 10 value units, and Home and End take it to its ends. A page routes a declared
// Slider its keys; a host that keeps the state without a page gives Key to
// Config.OnKey. It ignores every other key and every other focus. The next
// declaration's Changed reports it.
func (s *SliderState) Key(event gfx.KeyEvent) gfx.EventResult {
	if s.ID.IsZero() || event.Target != s.ID || s.off {
		return gfx.EventResult{}
	}
	unit := s.step
	if unit <= 0 {
		unit = (s.max - s.min) / 100
	}
	value, handled := SliderKeyDownLarge(s.Value, s.min, s.max, unit, 10, LTR, event.Key, event.Modifiers)
	if !handled {
		return gfx.EventResult{}
	}
	if value = s.fit(value); value != s.Value {
		s.Value, s.moved = value, true
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}
