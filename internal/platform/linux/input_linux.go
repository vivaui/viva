//go:build !android

package linux

import (
	"fmt"
	"slices"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

const xcbWheelStep = 48

type eventRouter struct {
	config  platform.Config
	present func(platform.Frame) error
	text    *linuxTextInput
	// clicks numbers consecutive presses; X reports none. Nil counts every
	// press as 1.
	clicks *input.ClickCounter
	// ime, when there is an input method daemon to talk to, sees the keys of a
	// focused text field before the field does.
	ime *linuxIME
	// scale is the window's device pixels per logical pixel; X reports device
	// pixels and the application works in logical ones. Nil means 1.
	scale func() float32
	// settings is the desktop's XSETTINGS as they stand, for the double-click
	// timing. Nil keeps the defaults.
	settings func() xsettings
	// modifierKeys are the keys that are down, so a modifier release knows
	// whether the other side of a pair still holds it.
	modifierKeys *modifierTracker
}

// modifierTracker follows the keys that are down by scancode.
type modifierTracker struct {
	down map[uint32]input.Modifiers
	// level3 holds the scancodes of Level3-shift keys that are down right now.
	// Servers that keep the level-3 modifier out of the core event state still
	// deliver these keys' press and release, so the held key is what selects the
	// third level, the way an XKB client updates its key state from the same
	// events.
	level3 map[uint32]bool
}

func newModifierTracker() *modifierTracker {
	return &modifierTracker{down: make(map[uint32]input.Modifiers), level3: make(map[uint32]bool)}
}

// modifierBit is the modifier a key sets while held. AltGr and Mode_switch are
// layout levels, not Alt, whatever key position they share.
func modifierBit(keysym uint32, key input.Key) input.Modifiers {
	if keysym == keysymLevel3 || keysym == keysymModeSwitch {
		return 0
	}
	return key.Modifier()
}

// press records a key going down.
func (tracker *modifierTracker) press(scancode uint32, keysym uint32, key input.Key) {
	if tracker == nil {
		return
	}
	tracker.down[scancode] = modifierBit(keysym, key)
	if keysym == keysymLevel3 {
		tracker.level3[scancode] = true
	}
}

// release forgets a key coming up and reports the bit stored for it, and
// whether the key was held. Reading the stored bit keeps a release in step
// with its press even where the key's normalized modifier differs (AltGr).
func (tracker *modifierTracker) release(scancode uint32) (input.Modifiers, bool) {
	if tracker == nil {
		return 0, false
	}
	bit, known := tracker.down[scancode]
	delete(tracker.down, scancode)
	delete(tracker.level3, scancode)
	return bit, known
}

// holds reports whether another key still sets the same modifier.
func (tracker *modifierTracker) holds(bit input.Modifiers) bool {
	if tracker == nil || bit == 0 {
		return false
	}
	for _, held := range tracker.down {
		if held == bit {
			return true
		}
	}
	return false
}

// level3Active reports whether a Level3-shift key is held, so text resolves to
// the third level even when the server leaves the level-3 bit out of the event
// state.
func (tracker *modifierTracker) level3Active() bool {
	if tracker == nil {
		return false
	}
	return len(tracker.level3) > 0
}

func (tracker *modifierTracker) reset() {
	if tracker == nil {
		return
	}
	tracker.down = make(map[uint32]input.Modifiers)
	tracker.level3 = make(map[uint32]bool)
}

// seed rebuilds the set from the keys the server reports down: entries it no
// longer has go, and modifier keys already held when the window gained the
// focus are added so their pair's release still finds them. It returns the
// scancodes retain dropped, in scan order.
func (tracker *modifierTracker) seed(keys [32]byte, bit func(scancode uint32) input.Modifiers) []uint32 {
	if tracker == nil {
		return nil
	}
	dropped := tracker.retain(keys)
	tracker.addHeld(keys, bit)
	return dropped
}

// addHeld adds the modifier keys the server reports down but this window never
// saw pressed, so their pair's release still finds them.
func (tracker *modifierTracker) addHeld(keys [32]byte, bit func(scancode uint32) input.Modifiers) {
	if tracker == nil {
		return
	}
	for scancode := uint32(0); scancode < 256; scancode++ {
		if keys[scancode/8]&(1<<(scancode%8)) == 0 {
			continue
		}
		if _, held := tracker.down[scancode]; held {
			continue
		}
		// Only keys that set a modifier matter; a held letter adds nothing.
		if value := bit(scancode); value != 0 {
			tracker.down[scancode] = value
		}
	}
}

// retain drops the keys the server says are no longer down. X reports keys
// pressed before this window had the focus only by their release, so a stale
// entry must go, while a key still held across the focus change must stay. It
// returns what it dropped, in scan order: a key that came up while another
// window or a grab held the keyboard left no release event here, so one is
// synthesized from the drop.
func (tracker *modifierTracker) retain(keys [32]byte) []uint32 {
	if tracker == nil {
		return nil
	}
	var dropped []uint32
	for scancode := range tracker.down {
		if scancode > 255 || keys[scancode/8]&(1<<(scancode%8)) == 0 {
			dropped = append(dropped, scancode)
			delete(tracker.down, scancode)
			delete(tracker.level3, scancode)
		}
	}
	slices.Sort(dropped)
	return dropped
}

// seedLevel3 marks the Level3-shift keys the server reports down but this window
// never saw pressed, so a held AltGr still selects the third level after the
// focus returns.
func (tracker *modifierTracker) seedLevel3(keys [32]byte, isLevel3 func(scancode uint32) bool) {
	if tracker == nil {
		return
	}
	for scancode := uint32(0); scancode < 256; scancode++ {
		if keys[scancode/8]&(1<<(scancode%8)) == 0 || !isLevel3(scancode) {
			continue
		}
		tracker.level3[scancode] = true
	}
}

// displayScale is the window's current scale.
func (router eventRouter) displayScale() float32 {
	if router.scale == nil {
		return 1
	}
	return router.scale()
}

// wantsKeyReleases reports whether the focused terminal asked for presses and
// releases of every key (platform.TextInput.KeyReleases).
func (router eventRouter) wantsKeyReleases() bool {
	return router.text != nil && router.text.enabled && router.text.input.Terminal && router.text.input.KeyReleases
}

// wantsModifierTap reports whether the application listens for a modifier
// pressed on its own (platform.Config.ModifierTaps) and key is one.
func (router eventRouter) wantsModifierTap(key input.Key) bool {
	return router.config.ModifierTaps && router.config.OnKey != nil && key.IsModifier()
}

func (router eventRouter) pointer(kind platform.PointerEventKind, event *xcbInputEvent) error {
	button := xcbPointerButton(event.Detail)
	scale := router.displayScale()
	count := 0
	if router.clicks != nil && (kind == platform.PointerDown || kind == platform.PointerUp) {
		if kind == platform.PointerDown {
			router.applyClickTiming()
			router.clicks.Press(time.Duration(event.Time)*time.Millisecond, uint8(button), float32(event.EventX)/scale, float32(event.EventY)/scale)
		}
		count = router.clicks.Current()
	} else if kind == platform.PointerDown || kind == platform.PointerUp {
		count = 1
	}
	pointerEvent := platform.PointerEvent{
		Kind:       kind,
		Button:     button,
		Modifiers:  xcbModifiers(event.State),
		X:          float32(event.EventX) / scale,
		Y:          float32(event.EventY) / scale,
		ScreenX:    float32(event.RootX) / scale,
		ScreenY:    float32(event.RootY) / scale,
		ClickCount: count,
	}
	if router.config.OnPointer != nil {
		frame, err := router.config.OnPointer(pointerEvent)
		if err := router.presentFrame(frame, err); err != nil {
			return err
		}
	}
	if router.text != nil {
		frame, handled, err := router.text.pointer(pointerEvent)
		if handled || err != nil {
			return router.presentFrame(frame, err)
		}
	}
	return nil
}

func (router eventRouter) pointerExit() error {
	if router.config.OnPointer == nil {
		return nil
	}
	frame, err := router.config.OnPointer(platform.PointerEvent{Kind: platform.PointerExit})
	return router.presentFrame(frame, err)
}

// pointerCancel reports that the window manager took the press for itself when it
// started a move or a resize: no release will follow, so the application must end
// the press here. It is a cancel, not an exit: an exit only says the pointer left
// the window, and a press keeps the pointer until its button comes up.
func (router eventRouter) pointerCancel() error {
	if router.config.OnPointer == nil {
		return nil
	}
	frame, err := router.config.OnPointer(platform.PointerEvent{Kind: platform.PointerCancel})
	return router.presentFrame(frame, err)
}

// effectiveState is the event state with the level-3 modifier set while a
// Level3-shift key is held. A server that leaves the level-3 bit out of the core
// event state still delivers the key's press and release, so the held key keeps
// the third level typeable, instead of falling back to the unshifted symbol.
func (router eventRouter) effectiveState(keymap *xcbKeymap, state uint16) uint16 {
	if router.modifierKeys.level3Active() && state&keymap.level3Mask() == 0 {
		return state | keymap.level3Mask()
	}
	return state
}

func (router eventRouter) effectiveModifiers(keymap *xcbKeymap, state uint16) input.Modifiers {
	modifiers := xcbModifiers(state)
	if (router.modifierKeys.level3Active() || state&keymap.level3Mask() != 0) && !router.modifierKeys.holds(input.ModifierAlt) {
		// Some XWayland maps report AltGr as Mod1 as well as (or instead of)
		// Mod5. It is a layout key, not a held ordinary Alt.
		modifiers &^= input.ModifierAlt
	}
	if (router.modifierKeys.level3Active() || state&keymap.level3Mask() != 0) && !router.modifierKeys.holds(input.ModifierControl) {
		modifiers &^= input.ModifierControl
	}
	return modifiers
}

func (router eventRouter) key(keymap *xcbKeymap, event *xcbInputEvent, repeat bool) error {
	key := keymap.key(event.Detail)
	state := router.effectiveState(keymap, event.State)
	modifiers := router.effectiveModifiers(keymap, state)
	physicalLevel3 := keymap.level3Key(event.Detail)
	keyEvent := platform.KeyEvent{Key: key, Modifiers: modifiers, Repeat: repeat, AltGr: physicalLevel3 || !key.IsModifier() && state&keymap.level3Mask() != 0}
	if modifiers&(input.ModifierControl|input.ModifierMeta) != 0 {
		// A chord is the same on every layout: Ctrl+C is the key that types c.
		// Shift is a modifier like the others, so Ctrl+Shift+C carries the same
		// base character as Ctrl+C (gfx.KeyEvent.Text), not the capital.
		keyEvent.Text = keymap.shortcutText(event.Detail, 0)
	} else {
		keyEvent.Text = keymap.text(event.Detail, state)
	}
	keysym := keymap.modifierKeysym(event.Detail, state)
	if physicalLevel3 {
		// The key's base column can name Alt_R in one layout and ISO_Level3_Shift
		// in another; the physical modifier must not become an ordinary Alt.
		key = input.KeyAltRight
		keyEvent.Key = key
		if !router.modifierKeys.holds(input.ModifierAlt) {
			keyEvent.Modifiers &^= input.ModifierAlt
		}
	}
	// 小键盘按当前 Num Lock 和 Shift 状态区分数字与导航键。
	if isKeypadKeysym(keysym) {
		key = normalizedKeysym(keysym)
		keyEvent.Key = key
		keyEvent.Text = keymap.text(event.Detail, state)
	}
	if key.IsModifier() && router.ime != nil {
		// An input method reads a lone modifier by its press and its release (a bare
		// Shift switches between Chinese and English), so it gets both.
		router.ime.pressModifier(keysym, event)
	}
	wanted := router.wantsKeyReleases()
	if wanted {
		keyEvent.Code = uint32(event.Detail)
		keyEvent.Text = keymap.shortcutText(event.Detail, 0)
		keyEvent.Typed = keymap.text(event.Detail, state)
		// 清空修饰状态会丢失小键盘数字的身份，需保留实际选中的字符。
		if isKeypadKeysym(keysym) {
			keyEvent.Text = keyEvent.Typed
		}
	}
	if handled, err := router.modifierPress(keyEvent, keysym, uint32(event.Detail)); handled {
		return err
	}
	shortcutEvent := keyEvent
	if router.config.OnShortcut != nil && key == input.KeyUnknown {
		shortcutEvent.Text = keymap.shortcutText(event.Detail, event.State)
	}
	if shortcutEvent.Key == input.KeySpace {
		shortcutEvent.Key, shortcutEvent.Text = input.KeyUnknown, " "
	}
	if shortcutEvent.Modifiers&(input.ModifierControl|input.ModifierMeta) != 0 &&
		router.config.OnShortcut != nil && platform.ShortcutCandidate(shortcutEvent) &&
		state&(keymap.level3Mask()|keymap.masks.modeSwitch) == 0 &&
		!(router.text != nil && router.text.state.Composing || router.ime != nil && router.ime.composing()) && !router.text.ownsChord(keyEvent) {
		frame, handled, err := router.config.OnShortcut(shortcutEvent)
		if err := router.presentFrame(frame, err); err != nil {
			return err
		}
		if handled {
			return nil
		}
	}
	// An input method gets the key first, and answers later; a key it does not
	// take comes back through deliverKey, in the order it was typed.
	// Preserve the layout's shortcut identity across an asynchronous IME reply,
	// while keeping AltGr and Mode_switch entirely on the text path.
	if state&(keymap.level3Mask()|keymap.masks.modeSwitch) != 0 {
		shortcutEvent = platform.KeyEvent{}
	}
	// A printable third-level symbol is already resolved from the XKB mapping.
	// Simple IBus engines may consume it or forward the base symbol; neither
	// may replace the layout's character. A running composition still owns its
	// keys, and dead keys still reach the native compose engine.
	_, printable := keysymRune(keysym)
	if keyEvent.AltGr && !physicalLevel3 && printable && !(router.text != nil && router.text.state.Composing) &&
		(router.ime == nil || !router.ime.composing()) {
		return router.deliverTypedWithShortcut(keyEvent, keysym, shortcutEvent)
	}
	imeEvent := *event
	imeEvent.State = state
	if router.ime != nil && router.ime.processKeyWithShortcut(keysym, &imeEvent, keyEvent, shortcutEvent) {
		return nil
	}
	return router.deliverTypedWithShortcut(keyEvent, keysym, shortcutEvent)
}

// modifierPress handles a modifier press: a terminal that asked for
// releases receives it with its bit set; anything else drops it before the
// input method or the application sees it.
func (router eventRouter) modifierPress(keyEvent platform.KeyEvent, keysym, scancode uint32) (bool, error) {
	router.modifierKeys.press(scancode, keysym, keyEvent.Key)
	if !keyEvent.Key.IsModifier() {
		return false, nil
	}
	if !router.wantsKeyReleases() {
		if router.wantsModifierTap(keyEvent.Key) {
			// The input method has had the key; the runtime is told as well so it can
			// tell a modifier pressed on its own.
			keyEvent.Code, keyEvent.Text, keyEvent.Typed = scancode, "", ""
			if bit := modifierBit(keysym, keyEvent.Key); bit != 0 {
				keyEvent.Modifiers |= bit
			}
			return true, router.deliverReleaseToApplication(keyEvent)
		}
		return true, nil
	}
	// AltGr and Mode_switch are not Alt: delivering them with Alt set would
	// leave the release unbalanced, since the modifier state never has it.
	if bit := modifierBit(keysym, keyEvent.Key); bit != 0 {
		keyEvent.Modifiers |= bit
	}
	return true, router.deliverKey(keyEvent)
}

// releaseModifiers reports the modifiers after a key came up. Drop the
// released bit here unless the other side of a pair still holds it. keysym
// names the key the press was tracked under; for a press this window never
// saw it keeps AltGr from becoming Alt.
func (router eventRouter) releaseModifiers(modifiers input.Modifiers, key input.Key, keysym uint32, scancode uint32) input.Modifiers {
	bit, known := router.modifierKeys.release(scancode)
	if !known {
		// A key whose press this window never saw still reports its class.
		bit = modifierBit(keysym, key)
	}
	if bit == 0 || router.modifierKeys.holds(bit) {
		return modifiers
	}
	return modifiers &^ bit
}

// deliverRelease delivers a key coming up to a terminal that asked for
// releases, without telling the input method: a release synthesized when focus
// is lost stands for a key the engine never saw go down.
func (router eventRouter) deliverRelease(keyEvent platform.KeyEvent) error {
	if !router.wantsKeyReleases() || router.config.OnKey == nil {
		return nil
	}
	// The event already carries the modifiers after the key came up; a modifier
	// whose other side is still held stays set.
	keyEvent.Release = true
	keyEvent.Repeat = false
	keyEvent.Text = ""
	keyEvent.Typed = ""
	return router.deliverReleaseToApplication(keyEvent)
}

// deliverTyped passes a key that no input method took through the dead keys and
// the Compose key, which turn a sequence of keys into one character, and then
// delivers it. A key that is part of a sequence delivers nothing itself.
func (router eventRouter) deliverTyped(keyEvent platform.KeyEvent, keysym uint32) error {
	return router.deliverTypedWithShortcut(keyEvent, keysym, keyEvent)
}

func (router eventRouter) deliverTypedWithShortcut(keyEvent platform.KeyEvent, keysym uint32, shortcut platform.KeyEvent) error {
	composing := router.text != nil && router.text.state.Composing || router.ime != nil && router.ime.composing()
	composedText := router.text != nil && router.text.compose.pending()
	if router.text != nil && !router.text.input.DisableIME {
		compose := &router.text.compose
		if keyEvent.Modifiers&(input.ModifierControl|input.ModifierAlt|input.ModifierMeta) != 0 {
			compose.reset()
		} else if composed, handled := compose.feed(keysym); handled {
			composedText = true
			if composed == "" {
				return nil
			}
			keyEvent.Text = composed
			if keyEvent.Typed != "" || keyEvent.Code != 0 {
				keyEvent.Typed = composed
			}
		}
	}
	// This path runs only after the input method declines the key. A character
	// produced by Compose/dead keys remains text even if it is one bound key.
	if shortcut.Key == input.KeySpace {
		shortcut.Key, shortcut.Text = input.KeyUnknown, " "
	}
	if !composing && !composedText && shortcut.Modifiers&(input.ModifierControl|input.ModifierMeta) == 0 &&
		router.config.OnShortcut != nil && platform.ShortcutCandidate(shortcut) && !router.text.ownsChord(keyEvent) {
		frame, handled, err := router.config.OnShortcut(shortcut)
		if err := router.presentFrame(frame, err); err != nil {
			return err
		}
		if handled {
			return nil
		}
	}
	return router.deliverKey(keyEvent)
}

// release delivers a key coming up to a terminal that asked for releases. The
// runtime drops a release whose press it never saw, which is what becomes of
// the key an input method consumed.
func (router eventRouter) release(keymap *xcbKeymap, event *xcbInputEvent) error {
	key := keymap.key(event.Detail)
	// The symbol at the state without the AltGr level: for the AltGr key itself
	// that is ISO_Level3_Shift, which is not Alt.
	keysym := keymap.modifierKeysym(event.Detail, event.State&^keymap.level3Mask())
	physicalLevel3 := keymap.level3Key(event.Detail)
	if isKeypadKeysym(keysym) {
		key = normalizedKeysym(keysym)
	}
	if physicalLevel3 {
		key = input.KeyAltRight
	}
	modifiers := router.releaseModifiers(router.effectiveModifiers(keymap, event.State), key, keysym, uint32(event.Detail))
	if !router.wantsKeyReleases() && !router.wantsModifierTap(key) || router.config.OnKey == nil {
		return nil
	}
	return router.deliverReleaseToApplication(platform.KeyEvent{Key: key, Modifiers: modifiers, Release: true, Code: uint32(event.Detail), AltGr: physicalLevel3 || !key.IsModifier() && event.State&keymap.level3Mask() != 0})
}

// deliverKey hands a key to the focused text field, then to the application.
func (router eventRouter) deliverKey(keyEvent platform.KeyEvent) error {
	if router.text != nil && !(keyEvent.Code != 0 && router.wantsKeyReleases()) {
		frame, handled, err := router.text.key(keyEvent)
		if handled || err != nil {
			return router.presentFrame(frame, err)
		}
	}
	if router.config.OnKey == nil || keyEvent.Key == input.KeyUnknown && keyEvent.Text == "" {
		return nil
	}
	frame, err := router.config.OnKey(keyEvent)
	return router.presentFrame(frame, err)
}

// deliverReleaseToApplication hands a key release to OnKey. A release names its
// key by code, not by text, so a code keeps it.
func (router eventRouter) deliverReleaseToApplication(keyEvent platform.KeyEvent) error {
	if router.config.OnKey == nil {
		return nil
	}
	frame, err := router.config.OnKey(keyEvent)
	return router.presentFrame(frame, err)
}

func xcbPointerButton(button uint8) gfx.PointerButton {
	switch button {
	case xcbButtonLeft:
		return gfx.PointerButtonPrimary
	case xcbButtonRight:
		return gfx.PointerButtonSecondary
	case xcbButtonMiddle:
		return gfx.PointerButtonMiddle
	case xcbButtonBack:
		return gfx.PointerButtonBack
	case xcbButtonForward:
		return gfx.PointerButtonForward
	default:
		return gfx.PointerButtonNone
	}
}

func (router eventRouter) scroll(event *xcbInputEvent) (bool, error) {
	if router.config.OnScroll == nil {
		return false, nil
	}
	scroll, ok := xcbScrollEvent(event.Detail)
	if !ok {
		return false, nil
	}
	scroll.Modifiers = xcbModifiers(event.State)
	scale := router.displayScale()
	scroll.X = float32(event.EventX) / scale
	scroll.Y = float32(event.EventY) / scale
	frame, err := router.config.OnScroll(scroll)
	return true, router.presentFrame(frame, err)
}

func (router eventRouter) presentFrame(frame platform.Frame, err error) error {
	if err != nil {
		return err
	}
	return router.present(frame)
}

func (win *window) reloadKeymap() error {
	setup := win.api.getSetup(win.connection)
	if setup == nil {
		return fmt.Errorf("linux: XCB returned no connection setup")
	}
	if setup.MaximumKeycode < setup.MinimumKeycode {
		return fmt.Errorf("linux: invalid X keyboard keycode range %d..%d", setup.MinimumKeycode, setup.MaximumKeycode)
	}
	count := uint16(setup.MaximumKeycode) - uint16(setup.MinimumKeycode) + 1
	if count == 0 || count > 255 {
		return fmt.Errorf("linux: unsupported X keyboard keycode count %d", count)
	}
	cookie := win.api.getKeyboardMapping(win.connection, setup.MinimumKeycode, uint8(count))
	var nativeError unsafe.Pointer
	reply := win.api.keyboardMappingReply(win.connection, cookie, &nativeError)
	if nativeError != nil {
		win.api.free(nativeError)
		if reply != nil {
			win.api.free(unsafe.Pointer(reply))
		}
		return fmt.Errorf("linux: query X keyboard mapping")
	}
	if reply == nil || reply.KeysymsPerKeycode == 0 {
		if reply != nil {
			win.api.free(unsafe.Pointer(reply))
		}
		return fmt.Errorf("linux: X server returned an empty keyboard mapping")
	}
	defer win.api.free(unsafe.Pointer(reply))
	total := int(count) * int(reply.KeysymsPerKeycode)
	keysyms := win.api.keyboardMappingKeysyms(reply)
	if keysyms == nil || total > int(reply.Length) {
		return fmt.Errorf("linux: X server returned an invalid keyboard mapping")
	}
	win.keymap.first = setup.MinimumKeycode
	win.keymap.last = setup.MaximumKeycode
	win.keymap.perKeycode = reply.KeysymsPerKeycode
	win.keymap.keysyms = append(win.keymap.keysyms[:0], unsafe.Slice(keysyms, total)...)
	win.readModifierMap()
	return nil
}

// readModifierMap finds which modifier bits AltGr, Mode_switch and Num Lock are
// on. A server that does not answer leaves the conventional bits in force.
func (win *window) readModifierMap() {
	cookie := win.api.getModifierMapping(win.connection)
	var nativeError unsafe.Pointer
	reply := win.api.modifierMappingReply(win.connection, cookie, &nativeError)
	if nativeError != nil {
		win.api.free(nativeError)
	}
	if reply == nil {
		return
	}
	defer win.api.free(unsafe.Pointer(reply))
	perModifier := int(reply.KeycodesPerModifier)
	keycodes := win.api.modifierMappingKeycodes(reply)
	if keycodes == nil || perModifier == 0 {
		return
	}
	win.keymap.setModifierMap(unsafe.Slice(keycodes, perModifier*8), perModifier)
}

func xcbModifiers(state uint16) input.Modifiers {
	var modifiers input.Modifiers
	if state&xcbModShift != 0 {
		modifiers |= input.ModifierShift
	}
	if state&xcbModControl != 0 {
		modifiers |= input.ModifierControl
	}
	// Core X11 does not name Alt or Meta. The conventional desktop mapping is
	// Mod1=Alt and Mod4=Meta; layouts requiring XKB remapping remain unsupported.
	if state&xcbMod1 != 0 {
		modifiers |= input.ModifierAlt
	}
	if state&xcbMod4 != 0 {
		modifiers |= input.ModifierMeta
	}
	return modifiers
}

func xcbScrollEvent(button uint8) (platform.ScrollEvent, bool) {
	switch button {
	case xcbButtonScrollUp:
		return platform.ScrollEvent{DeltaY: -xcbWheelStep}, true
	case xcbButtonScrollDown:
		return platform.ScrollEvent{DeltaY: xcbWheelStep}, true
	case xcbButtonScrollLeft:
		return platform.ScrollEvent{DeltaX: -xcbWheelStep}, true
	case xcbButtonScrollRight:
		return platform.ScrollEvent{DeltaX: xcbWheelStep}, true
	default:
		return platform.ScrollEvent{}, false
	}
}

// applyClickTiming brings the click counter in line with the settings before a press
// is counted, so a change the user makes applies to the next click.
func (router eventRouter) applyClickTiming() {
	if router.settings == nil || router.clicks == nil {
		return
	}
	router.clicks.Interval, router.clicks.Distance = clickTiming(router.settings(), router.displayScale())
}

// inputSettings is the window's current XSETTINGS.
func (win *window) inputSettings() xsettings {
	if win.tracker == nil {
		return xsettings{}
	}
	return win.tracker.settings
}
