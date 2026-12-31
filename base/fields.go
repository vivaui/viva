package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/text"
)

type InputSnapshot struct {
	ID    gfx.ID
	Label string
	// Alignment places the text within the content rectangle. Zero preserves
	// the ordinary direction-dependent start alignment, which is left-to-right
	// for Latin text. AlignRight suits a numeric field. The label, caret,
	// selection, composition and platform editor all take the same alignment.
	Alignment    gfx.Alignment
	Value        string
	DisplayValue string
	Placeholder  string
	// PlaceholderColor colors Placeholder; zero keeps the theme's muted foreground.
	PlaceholderColor Color
	Hint             string
	Disabled         bool
	ReadOnly         bool
	Invalid          bool
	// Warning paints the field with the warning border: something to look at, not a
	// failure. Invalid wins over it.
	Warning         bool
	Secure          bool
	Focused         bool
	PlatformEditing bool
	// HideEditorText makes the platform editor behind a focused input invisible and the
	// component paint the text, selection, composition and caret itself; the editor is
	// only where input arrives (give Caret, SelectionStart/End and CompositionStart/End,
	// and set ShowCaret while the field is focused). A platform that lays out its own text
	// can put the line a fraction of a pixel away from the canvas line; with the text
	// painted here it cannot move when the field opens. A fixed-pitch field does this
	// always (see InputTextStyle.Mono).
	HideEditorText bool
	NavigationKeys bool
	// SelectAllOnFocus selects the whole value when the keyboard enters the
	// field, which the runtime does before the frame that shows it (see
	// ui.SelectAllOnFocus): the press that enters it, a Tab, or an initial focus.
	// It changes nothing of the field's later presses or its editing.
	SelectAllOnFocus bool
	ShowCaret        bool
	Caret            int
	SelectionStart   int
	SelectionEnd     int
	// SelectionRanges, when nonempty, replaces the single selection for
	// painting: the selections of a multi-selection editor (see
	// text.Editor.SelectionSpansInto). They are byte offsets into Value, in
	// order, non-overlapping, and may sit anywhere on the line. Collapsed ones
	// paint nothing. The caret is still Caret, so only the primary selection has
	// one.
	SelectionRanges  []text.Span
	CompositionStart int
	CompositionEnd   int
	// Text styles the text of the field: its size, weight and color. The zero value is the
	// theme's body size, regular weight and foreground, which is what the shadcn field is.
	Text style.InputTextStyle
	// Blink is the phase of the caret a field paints itself (see InputTextStyle.Mono and
	// HideEditorText): the caret is drawn only while it is lit. Nil keeps it lit.
	Blink *CaretBlink
	// Scroll keeps a value too long for the field's line in view of its caret, when the
	// component paints the line itself (see HideEditorText and InputTextStyle.Mono). A
	// field that lets the platform editor paint its text does not need it: the platform
	// scrolls the line for its own caret. Nil leaves the line where it is, which is where
	// a value that fits stays.
	Scroll *InputScroll
	// PaintLine draws the value in place of the ordinary label, in the rectangle and style
	// the label would have: runs of different colors, which must be as wide as the plain
	// text for the caret to be where it is. It needs a field whose text the component
	// paints (see HideEditorText and InputTextStyle.Mono). It is not called for a Secure
	// field, for the placeholder, or for the glyphs repainted on a selection.
	PaintLine func(*gfx.Canvas, string, gfx.Rect, gfx.TextStyle)
}
