// Package inputnumber is the opt-in page control for a number field: a text
// field with two step buttons at its right edge. A page keeps an InputNumber
// in its model beside the number it edits:
//
//	m.port = inputnumber.New().Min(1).Max(65535)
//	// in the page:
//	m.port.View("Port", &m.portValue).Width(160)
//	if m.port.Changed() {
//		// the user entered or stepped to a new number; m.portValue holds it
//	}
//
// The user types a number and it is taken when the field loses the focus or
// Enter is pressed; text that is not a number is put back to the number the
// field held. A number outside Min and Max is brought into range. Up and Down
// step the number by Step while the field has the focus, PageUp and PageDown by
// ten steps, and Home and End go to Min and Max when they are set. The buttons
// step it too, and are dimmed at the ends of the range.
//
// Precision is how many decimals the number is shown and kept with; it follows
// Step by default, so a step of 0.1 shows one decimal. The number is a float64:
// whole numbers up to 2^53 are exact.
//
// It is a separate package so an application that does not import it pays
// nothing for it. Keep an InputNumber in the model: it holds the field and the
// handlers, so a warm paint allocates nothing. Do not copy an InputNumber after
// it has been declared.
package inputnumber

import (
	"math"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var (
	minusIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(5, 12), gfx.LineTo(19, 12),
	}}
	plusIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(5, 12), gfx.LineTo(19, 12), gfx.MoveTo(12, 5), gfx.LineTo(12, 19),
	}}
)

// InputNumber is one number field. Configure it with the chainable methods; they
// may be called before each View.
type InputNumber struct {
	field ui.Field
	keyFn func(gfx.KeyEvent) gfx.EventResult

	min, max   float64
	step       float64
	stepPlaces int // decimals step has, worked out when it is set
	precision  int // decimals; negative follows step
	hint       string
	readOnly   bool
	decrease   string
	increase   string
	fieldID    gfx.ID
	fieldOpt   [1]ui.Option

	value    *float64
	shown    float64 // the number the field's text was made from
	shownSet bool
	focused  bool // the field had the focus in the last paint
	changed  bool
	reported bool
}

// New returns a number field with no range, a step of one and no decimals.
func New() *InputNumber {
	n := &InputNumber{min: math.Inf(-1), max: math.Inf(1), step: 1, precision: -1, decrease: "Decrease", increase: "Increase"}
	n.keyFn = n.key
	return n
}

// Min is the least number the field takes.
func (n *InputNumber) Min(min float64) *InputNumber {
	n.min = min
	return n
}

// Max is the greatest number the field takes.
func (n *InputNumber) Max(max float64) *InputNumber {
	n.max = max
	return n
}

// Step is how much the buttons and the arrow keys change the number; one by
// default. It must be above zero.
func (n *InputNumber) Step(step float64) *InputNumber {
	if step > 0 {
		n.step, n.stepPlaces = step, places(step)
	}
	return n
}

// Precision is how many decimals the number is shown and kept with. By default it
// is as many as Step has.
func (n *InputNumber) Precision(decimals int) *InputNumber {
	n.precision = max(decimals, 0)
	return n
}

// Placeholder is the text shown while the field is empty.
func (n *InputNumber) Placeholder(text string) *InputNumber {
	n.hint = text
	return n
}

// ReadOnly shows the number and takes no input.
func (n *InputNumber) ReadOnly() *InputNumber {
	n.readOnly = true
	return n
}

// Editable clears ReadOnly, for a page that enables editing later.
func (n *InputNumber) Editable() *InputNumber {
	n.readOnly = false
	return n
}

// ButtonLabels are the accessible names of the two step buttons, "Decrease" and
// "Increase" by default, for a page in another language.
func (n *InputNumber) ButtonLabels(decrease, increase string) *InputNumber {
	n.decrease, n.increase = decrease, increase
	return n
}

// FieldID gives the text field an identity of the application's own instead of the
// one its place gives it. It is for a runner that resolves the platform text
// service by an application identity, such as a component preview.
func (n *InputNumber) FieldID(id gfx.ID) *InputNumber {
	n.fieldID, n.fieldOpt[0] = id, ui.WithID(id)
	return n
}

// Field is the text field behind the number, for a runner that binds the editor
// the platform edits to it with Field.Bind. A page does not need it.
func (n *InputNumber) Field() *ui.Field { return &n.field }

// Changed reports whether the user entered or stepped to a new number in the
// paint that delivered it.
func (n *InputNumber) Changed() bool { return n.reported }

// decimals is how many decimals the number carries.
func (n *InputNumber) decimals() int {
	if n.precision >= 0 {
		return n.precision
	}
	return n.stepPlaces
}

// places is how many decimals x has written in its shortest exact form.
func places(x float64) int {
	text := strconv.FormatFloat(x, 'f', -1, 64)
	if dot := strings.IndexByte(text, '.'); dot >= 0 {
		return len(text) - dot - 1
	}
	return 0
}

// tidy is x in range and rounded to the decimals the field keeps.
func (n *InputNumber) tidy(x float64) float64 {
	scale := math.Pow10(n.decimals())
	x = math.Round(x*scale) / scale
	return math.Min(math.Max(x, n.min), n.max)
}

func (n *InputNumber) format(x float64) string {
	return strconv.FormatFloat(x, 'f', n.decimals(), 64)
}

// parse is the number a text holds. A text with no digits, or one that is not a
// number, holds none.
func parse(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	x, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
		return 0, false
	}
	return x, true
}

// show puts x in the field's text.
func (n *InputNumber) show(x float64) {
	n.field.SetText(n.format(x))
	n.shown, n.shownSet = x, true
	n.field.Invalid = false
}

// take makes x the number of the field and reports whether it changed.
func (n *InputNumber) take(x float64) {
	x = n.tidy(x)
	if x != *n.value {
		*n.value, n.changed = x, true
	}
	n.show(*n.value)
}

// commit takes the number the field's text holds, or puts the held one back.
func (n *InputNumber) commit() {
	if x, ok := parse(n.field.Text()); ok {
		n.take(x)
		return
	}
	n.show(*n.value)
}

// stepBy changes the number by delta steps, from what the field's text says.
func (n *InputNumber) stepBy(delta float64) {
	from := *n.value
	if x, ok := parse(n.field.Text()); ok {
		from = n.tidy(x)
	}
	n.take(from + delta*n.step)
}

func (n *InputNumber) key(event gfx.KeyEvent) gfx.EventResult {
	if n.readOnly || n.value == nil {
		return gfx.EventResult{}
	}
	switch event.Key {
	case gfx.KeyUp:
		n.stepBy(1)
	case gfx.KeyDown:
		n.stepBy(-1)
	case gfx.KeyPageUp:
		n.stepBy(10)
	case gfx.KeyPageDown:
		n.stepBy(-10)
	case gfx.KeyHome:
		if math.IsInf(n.min, 0) {
			return gfx.EventResult{}
		}
		n.take(n.min)
	case gfx.KeyEnd:
		if math.IsInf(n.max, 0) {
			return gfx.EventResult{}
		}
		n.take(n.max)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

// View declares the field, showing and editing *value. label names it for
// assistive technology. The row is one control high; give it a Width.
func (n *InputNumber) View(label string, value *float64) ui.Box {
	if n == nil {
		panic("inputnumber: View needs its InputNumber")
	}
	if value == nil {
		panic("inputnumber: View needs the number")
	}
	n.reported, n.changed = n.changed, false
	n.value = value
	if math.IsNaN(*value) {
		*value = 0
	}
	*value = n.tidy(*value)
	focused := n.focused
	// Out of the field, the text follows the number the page holds.
	if !n.shownSet || (!focused && *value != n.shown) {
		n.show(*value)
	}
	n.field.ReadOnly = n.readOnly
	theme := ui.PageTheme()
	// Leave room for two 24px targets even at compact density.
	height := max(26, theme.Metrics.ControlHeight)
	size := max(24, height-8)
	inset := (height - size) / 2
	row := ui.Row().Items(ui.Center).PadRight(inset)
	row.Children(func() {
		var options []ui.Option
		if !n.fieldID.IsZero() {
			options = n.fieldOpt[:]
		}
		// Keep TextField's edit menu, including Copy on a read-only number.
		// Only its surface belongs to the enclosing row.
		field := ui.TextField(&n.field, label, n.hint, options...).Grow(1).MinHeight(height).
			Background(gfx.Color{}).Border(0, gfx.Color{}).Shadow(gfx.ShadowNone).
			PadSides(0, inset, 0, theme.Metrics.TextInsetX())
		field.OnKey(n.keyFn)
		if field.Submitted() {
			n.commit()
		}
		step := func(name string, icon gfx.Icon, atLimit bool) bool {
			return ui.Button(name).Icon(icon).IconOnly().Ghost().Height(size).Shrink(0).Disabled(n.readOnly || atLimit).Clicked()
		}
		if step(n.decrease, minusIcon, *value <= n.min) {
			n.stepBy(-1)
		}
		if step(n.increase, plusIcon, *value >= n.max) {
			n.stepBy(1)
		}
		now := n.field.HasEditFocus()
		if n.focused && !now {
			n.commit()
		} else if now {
			// While it is edited, text that is not a number is marked.
			_, ok := parse(n.field.Text())
			n.field.Invalid = !ok && n.field.Text() != ""
		}
		n.focused = now
		// The field and buttons share one surface and keep separate hit regions.
		look := ui.CurrentFrame().TextEntryLook(theme, gfx.State{
			Focused: now, Invalid: n.field.Invalid, Warning: n.field.Warning, Disabled: n.field.Disabled,
		})
		row.Background(look.Fill).Stroke(look.BorderWidth, look.Border).Radius(look.Radius).Shadow(look.Shadow)
	})
	return row
}
