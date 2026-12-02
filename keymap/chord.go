package keymap

import (
	"strings"

	"github.com/vivaui/viva/gfx"
)

// Chord is a modifier set and one key: a printable character in Char, a named
// key in Key, or a mouse button in Button. A valid chord sets exactly one of the
// three. Letters are stored in lower case, so Shift+P is Modifiers Shift with
// Char 'p'. The zero Chord is no chord at all.
//
// The buttons a chord may use are the middle button and the two side buttons
// (gfx.PointerButtonMiddle, PointerButtonBack, PointerButtonForward): the
// primary and secondary buttons select, drag and open menus, so a chord never
// takes them.
type Chord struct {
	Modifiers gfx.Modifiers
	Char      byte
	Key       gfx.Key
	Button    gfx.PointerButton
}

const modifierMask = gfx.ModifierShift | gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierMeta

// namedKeys are the keys without text a chord may use: the label a sentence
// shows, the keycap a menu shows, and the name a settings file keeps. Space is
// not here; it is the character ' '.
var namedKeys = [...]struct {
	key    gfx.Key
	label  string
	keycap string
	saved  string
}{
	{gfx.KeyTab, "Tab", "Tab", "tab"},
	{gfx.KeyPageUp, "PageUp", "PgUp", "page_up"},
	{gfx.KeyPageDown, "PageDown", "PgDn", "page_down"},
	{gfx.KeyLeft, "Left", "←", "left"},
	{gfx.KeyRight, "Right", "→", "right"},
	{gfx.KeyEnter, "Enter", "↵", "enter"},
	{gfx.KeyEscape, "Esc", "Esc", "escape"},
	{gfx.KeyUp, "Up", "↑", "up"},
	{gfx.KeyDown, "Down", "↓", "down"},
	{gfx.KeyHome, "Home", "Home", "home"},
	{gfx.KeyEnd, "End", "End", "end"},
	{gfx.KeyBackspace, "Backspace", "⌫", "backspace"},
	{gfx.KeyDelete, "Delete", "Del", "delete"},
	{gfx.KeyInsert, "Insert", "Ins", "insert"},
	{gfx.KeyF1, "F1", "F1", "f1"},
	{gfx.KeyF2, "F2", "F2", "f2"},
	{gfx.KeyF3, "F3", "F3", "f3"},
	{gfx.KeyF4, "F4", "F4", "f4"},
	{gfx.KeyF5, "F5", "F5", "f5"},
	{gfx.KeyF6, "F6", "F6", "f6"},
	{gfx.KeyF7, "F7", "F7", "f7"},
	{gfx.KeyF8, "F8", "F8", "f8"},
	{gfx.KeyF9, "F9", "F9", "f9"},
	{gfx.KeyF10, "F10", "F10", "f10"},
	{gfx.KeyF11, "F11", "F11", "f11"},
	{gfx.KeyF12, "F12", "F12", "f12"},
}

// mouseButtons are the mouse buttons a chord may use, written the same three
// ways as namedKeys.
var mouseButtons = [...]struct {
	button gfx.PointerButton
	label  string
	keycap string
	saved  string
}{
	{gfx.PointerButtonMiddle, "Middle Click", "Middle Click", "mouse_middle"},
	{gfx.PointerButtonBack, "Mouse Back", "Mouse Back", "mouse_back"},
	{gfx.PointerButtonForward, "Mouse Forward", "Mouse Forward", "mouse_forward"},
}

func mouseButton(button gfx.PointerButton) (int, bool) {
	for index := range mouseButtons {
		if mouseButtons[index].button == button {
			return index, true
		}
	}
	return 0, false
}

func namedKey(key gfx.Key) (int, bool) {
	for index := range namedKeys {
		if namedKeys[index].key == key {
			return index, true
		}
	}
	return 0, false
}

// Valid reports whether the chord can be bound: only the four modifiers, and
// one of a named key, a printable ASCII character that is not an upper-case
// letter, or the middle or a side mouse button.
func (chord Chord) Valid() bool {
	if chord.Modifiers&^modifierMask != 0 {
		return false
	}
	if chord.Button != gfx.PointerButtonNone {
		_, bound := mouseButton(chord.Button)
		return bound && chord.Key == gfx.KeyUnknown && chord.Char == 0
	}
	if chord.Key != gfx.KeyUnknown {
		_, named := namedKey(chord.Key)
		return named && chord.Char == 0
	}
	return chord.Char >= ' ' && chord.Char <= '~' && !(chord.Char >= 'A' && chord.Char <= 'Z')
}

// FromEvent is the chord a key event presses: a named key, Space, or the one
// character of event.Text with the modifiers in effect. ok is false for an
// event that is not a bindable chord: a modifier on its own, text of more than
// one byte, a key a chord cannot name.
func FromEvent(event gfx.KeyEvent) (chord Chord, ok bool) {
	if event.Key != gfx.KeyUnknown {
		if _, named := namedKey(event.Key); named {
			chord = Chord{Modifiers: event.Modifiers, Key: event.Key}
			return chord, chord.Valid()
		}
		if event.Key == gfx.KeySpace {
			return Chord{Modifiers: event.Modifiers, Char: ' '}, true
		}
	}
	if len(event.Text) != 1 {
		return Chord{}, false
	}
	char := event.Text[0]
	if char >= 'A' && char <= 'Z' {
		char += 'a' - 'A'
	}
	chord = Chord{Modifiers: event.Modifiers, Char: char}
	return chord, chord.Valid()
}

// FromPointer is the chord a press of a mouse button makes: the button with the
// modifiers held. ok is false for a button a chord cannot use: the primary and
// secondary buttons, or none. A shortcut acts on the press, so a caller that
// records chords offers PointerDown events.
func FromPointer(event gfx.PointerEvent) (chord Chord, ok bool) {
	chord = Chord{Modifiers: event.Modifiers & modifierMask, Button: event.Button}
	if !chord.Valid() {
		return Chord{}, false
	}
	return chord, true
}

// IsMouse reports whether the chord is a mouse button rather than a key.
func (chord Chord) IsMouse() bool { return chord.Button != gfx.PointerButtonNone }

// Label is the chord as a sentence, modifiers first: "Cmd+Shift+P",
// "Ctrl+Tab", "Alt+Space". The names are the same on every platform; a menu
// that wants the platform's symbols uses Keycaps. An invalid chord has no label.
func (chord Chord) Label() string {
	if !chord.Valid() {
		return ""
	}
	var label strings.Builder
	if chord.Modifiers&gfx.ModifierMeta != 0 {
		label.WriteString("Cmd+")
	}
	if chord.Modifiers&gfx.ModifierControl != 0 {
		label.WriteString("Ctrl+")
	}
	if chord.Modifiers&gfx.ModifierAlt != 0 {
		label.WriteString("Alt+")
	}
	if chord.Modifiers&gfx.ModifierShift != 0 {
		label.WriteString("Shift+")
	}
	if index, ok := mouseButton(chord.Button); ok {
		label.WriteString(mouseButtons[index].label)
		return label.String()
	}
	if index, ok := namedKey(chord.Key); ok {
		label.WriteString(namedKeys[index].label)
		return label.String()
	}
	if chord.Char == ' ' {
		label.WriteString("Space")
		return label.String()
	}
	label.WriteByte(upper(chord.Char))
	return label.String()
}

// printable is every character a chord's key may be, in order from ' ': a keycap
// is a slice of it, since converting a byte to a string allocates and keycaps are
// painted on every menu.
const printable = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"

// keycapText is the text of a printable character c.
func keycapText(c byte) string { return printable[c-' ' : c-' '+1] }

// Keycaps appends the chord split into the keycaps a menu shows, one per
// modifier and then the key, and returns the extended slice. Where the platform
// has symbols for the modifiers it uses them, and the order is the platform's:
// ⌃ ⌥ ⇧ ⌘ on macOS, Ctrl Alt Shift Win elsewhere. An invalid chord appends
// nothing. With a dst that has room the call does not allocate.
func (chord Chord) Keycaps(dst []string) []string {
	if !chord.Valid() {
		return dst
	}
	if chord.Modifiers&gfx.ModifierControl != 0 {
		dst = append(dst, modifierKeycap(gfx.ModifierControl))
	}
	if chord.Modifiers&gfx.ModifierAlt != 0 {
		dst = append(dst, modifierKeycap(gfx.ModifierAlt))
	}
	if chord.Modifiers&gfx.ModifierShift != 0 {
		dst = append(dst, modifierKeycap(gfx.ModifierShift))
	}
	if chord.Modifiers&gfx.ModifierMeta != 0 {
		dst = append(dst, modifierKeycap(gfx.ModifierMeta))
	}
	if index, ok := mouseButton(chord.Button); ok {
		return append(dst, mouseButtons[index].keycap)
	}
	if index, ok := namedKey(chord.Key); ok {
		return append(dst, namedKeys[index].keycap)
	}
	if chord.Char == ' ' {
		return append(dst, "Space")
	}
	return append(dst, keycapText(upper(chord.Char)))
}

// Name is the chord's key as a settings file writes it, without the modifiers:
// the character, the name of a named key ("page_up", "f5"), or of a mouse
// button ("mouse_middle", "mouse_back", "mouse_forward"). An invalid chord has
// no name. Parse reads it back.
func (chord Chord) Name() string {
	if !chord.Valid() {
		return ""
	}
	if index, ok := mouseButton(chord.Button); ok {
		return mouseButtons[index].saved
	}
	if index, ok := namedKey(chord.Key); ok {
		return namedKeys[index].saved
	}
	return string([]byte{chord.Char})
}

// Parse is the inverse of Name: the chord with the given modifiers and the key
// the name stands for. An upper-case letter is read as its lower-case form. ok
// is false for a name that is neither a named key, a mouse button nor one
// character, and for a result that is not a valid chord.
func Parse(modifiers gfx.Modifiers, name string) (Chord, bool) {
	for index := range mouseButtons {
		if mouseButtons[index].saved == name {
			chord := Chord{Modifiers: modifiers, Button: mouseButtons[index].button}
			return chord, chord.Valid()
		}
	}
	for index := range namedKeys {
		if namedKeys[index].saved == name {
			chord := Chord{Modifiers: modifiers, Key: namedKeys[index].key}
			return chord, chord.Valid()
		}
	}
	if len(name) != 1 {
		return Chord{}, false
	}
	char := name[0]
	if char >= 'A' && char <= 'Z' {
		char += 'a' - 'A'
	}
	chord := Chord{Modifiers: modifiers, Char: char}
	return chord, chord.Valid()
}

func upper(char byte) byte {
	if char >= 'a' && char <= 'z' {
		return char - ('a' - 'A')
	}
	return char
}
