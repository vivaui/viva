//go:build darwin || linux

package capi_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

const (
	formsStateFocused   = uint32(1 << 0)
	formsStateComposing = uint32(1 << 1)
	formsStateChanged   = uint32(1 << 2)
	formsStateSubmitted = uint32(1 << 3)
)

func openFormsLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(formsClientPath)
	if err != nil {
		t.Fatalf("open forms client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

// formsSymbolGrowthHook, when set by a test, runs a controlled stack growth
// before the symbol pointer is returned. It reproduces the case where a bridge
// captured a Go address before dlsym's call frame grew the stack.
var formsSymbolGrowthHook func()

//go:noinline
func formsGrowStack(depth int) {
	var pad [16 * 1024]byte
	pad[0] = byte(depth)
	pad[len(pad)-1] = byte(depth ^ 0x5a)
	if depth > 0 {
		formsGrowStack(depth - 1)
	}
	runtime.KeepAlive(pad[:])
}

func formsSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	if formsSymbolGrowthHook != nil {
		formsSymbolGrowthHook()
	}
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("forms client symbol %s: %v", name, err)
	}
	return sym
}

func formsCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(formsSym(t, lib, name), instance, a, b)
}

func formsMount(t *testing.T, lib library) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount forms client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	return slot
}

func formsStat(t *testing.T, lib library, instance uintptr, which uint32) int {
	t.Helper()
	return int(formsCall(t, lib, "viva_forms_stat", instance, uint64(which), 0))
}

func formsField(t *testing.T, lib library, instance uintptr, slot, sub uint32) int {
	t.Helper()
	return int(formsCall(t, lib, "viva_forms_field", instance, uint64(slot), uint64(sub)))
}

type formsTextDesc struct {
	Slot     uint32
	Cap      uint32
	Buf      uintptr
	Len      uint32
	Reserved uint32
}

func formsText(t *testing.T, lib library, instance uintptr, slot uint32) string {
	t.Helper()
	fn := formsSym(t, lib, "viva_forms_text")
	buf := make([]byte, 512)
	desc := formsTextDesc{Slot: slot, Cap: uint32(len(buf))}
	var pins runtime.Pinner
	pins.Pin(&buf[0])
	pins.Pin(&desc)
	defer pins.Unpin()
	desc.Buf = uintptr(unsafe.Pointer(&buf[0]))
	if got := callPlugin(fn, instance, uint64(uintptr(unsafe.Pointer(&desc))), 0); got < 0 {
		t.Fatalf("forms_text slot %d: %d", slot, got)
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(desc)
	if desc.Len > uint32(len(buf)) {
		t.Fatalf("forms_text slot %d: length %d exceeds buffer %d", slot, desc.Len, len(buf))
	}
	return string(buf[:desc.Len])
}

func openFormsDriver(t *testing.T, view func()) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func TestFormsTextFieldAndTextArea(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	snap := driver.Snapshot()
	hit := hitOf(t, snap, "Display name")
	if hit.ID.IsZero() || !hit.Focusable {
		t.Fatalf("Display name hit = %+v", hit)
	}
	if got := formsText(t, lib, instance, 0); got != "Ada" {
		t.Fatalf("initial display value = %q, want Ada", got)
	}
	if got := formsText(t, lib, instance, 1); got != "Hello" {
		t.Fatalf("initial bio value = %q, want Hello", got)
	}
	t.Logf("labels=%v hits=%v nodes=%+v", labels(snap), snap.Hits, driver.Accessibility())

	center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
	if err := driver.Click(center.X, center.Y); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateFocused == 0 {
		t.Fatalf("display flags after click = %#x, want focused", got)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Display name" {
		t.Fatalf("focused label = %q, want Display name", got)
	}

	// Type delivers the edit and repaints at once (driver.redrawText).
	if err := driver.Type("!"); err != nil {
		t.Fatalf("Type: %v", err)
	}
	if got := formsText(t, lib, instance, 0); !strings.HasSuffix(got, "!") {
		t.Fatalf("display value after type = %q, want suffix !", got)
	}
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateChanged == 0 {
		t.Fatalf("display flags after type = %#x, want changed", got)
	}

	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatalf("Tab: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Tab: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Bio" {
		t.Fatalf("focused label after Tab = %q, want Bio", got)
	}
	if got := formsField(t, lib, instance, 1, 0); uint32(got)&formsStateFocused == 0 {
		t.Fatalf("bio flags after Tab = %#x, want focused", got)
	}

	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatalf("Shift+Tab: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after Shift+Tab: %v", err)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Display name" {
		t.Fatalf("focused label after Shift+Tab = %q, want Display name", got)
	}

	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatalf("Enter: %v", err)
	}
	if formsStat(t, lib, instance, 0) != 1 {
		t.Fatalf("submit events = %d, want 1", formsStat(t, lib, instance, 0))
	}
	if formsStat(t, lib, instance, 1) != 1 {
		t.Fatalf("submit key = %d, want 1", formsStat(t, lib, instance, 1))
	}
	if formsStat(t, lib, instance, 14) != 1 {
		t.Fatalf("the C plugin never saw VIVA_INPUT_SUBMITTED in its input state")
	}
	if formsStat(t, lib, instance, 7) != 1 || formsStat(t, lib, instance, 8) != 1 || formsStat(t, lib, instance, 9) != 0 {
		t.Fatalf("edit callback owner/gen/bad = %d/%d/%d",
			formsStat(t, lib, instance, 7), formsStat(t, lib, instance, 8), formsStat(t, lib, instance, 9))
	}

	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatalf("Escape: %v", err)
	}
	if formsStat(t, lib, instance, 3) != 1 {
		t.Fatalf("cancel events = %d, want 1", formsStat(t, lib, instance, 3))
	}
	if formsStat(t, lib, instance, 6) != 2 {
		t.Fatalf("last edit action = %d, want cancel (2)", formsStat(t, lib, instance, 6))
	}
}

func TestFormsInputSelectionAndComposition(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	hit := hitOf(t, driver.Snapshot(), "Display name")
	center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
	if err := driver.Click(center.X, center.Y); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}

	// The plugin sets selection [1,3) in bytes; the host reports it back.
	if got := formsCall(t, lib, "viva_forms_set_selection", instance, uint64(1)|uint64(3)<<32, 0); got != 0 {
		t.Fatalf("set_selection: %s", capi.Status(got))
	}
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after selection: %v", err)
	}
	if s, e, c := formsField(t, lib, instance, 0, 1), formsField(t, lib, instance, 0, 2), formsField(t, lib, instance, 0, 3); s != 1 || e != 3 || c != 3 {
		t.Fatalf("selection after set = [%d,%d) caret %d, want [1,3) caret 3", s, e, c)
	}

	// Chinese IME preedit is visible text and the state says it is composing.
	if err := driver.Compose("HOME"); err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateComposing == 0 {
		t.Fatalf("flags during composition = %#x, want composing", got)
	}
	if got := formsText(t, lib, instance, 0); got != "AHOME" {
		t.Fatalf("value during composition = %q, want AHOME", got)
	}
	if s, e := formsField(t, lib, instance, 0, 4), formsField(t, lib, instance, 0, 5); s != 1 || e != 5 {
		t.Fatalf("composition byte range = [%d,%d), want [1,5)", s, e)
	}

	// Enter during composition commits the composition; it must not submit.
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatalf("Key Enter during composition: %v", err)
	}
	if formsStat(t, lib, instance, 0) != 0 || formsStat(t, lib, instance, 14) != 0 {
		t.Fatalf("Enter during composition submitted: events=%d saw=%d",
			formsStat(t, lib, instance, 0), formsStat(t, lib, instance, 14))
	}
	if got := formsText(t, lib, instance, 0); got != "AHOME" {
		t.Fatalf("value after composition Enter = %q, want AHOME", got)
	}

	// Ending composition commits the visible preedit and clears the flag.
	if err := driver.Compose("ni"); err != nil {
		t.Fatalf("Compose ni: %v", err)
	}
	if got := formsText(t, lib, instance, 0); got != "AHOMEni" {
		t.Fatalf("value during second composition = %q, want AHOMEni", got)
	}
	if err := driver.Compose(""); err != nil {
		t.Fatalf("Compose empty: %v", err)
	}
	if got := formsText(t, lib, instance, 0); got != "AHOMEni" {
		t.Fatalf("value after ending composition = %q, want AHOMEni", got)
	}
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateComposing != 0 {
		t.Fatalf("flags after composition ended = %#x, still composing", got)
	}
	if err := driver.Type("你"); err != nil {
		t.Fatalf("Type Chinese: %v", err)
	}
	if got := formsText(t, lib, instance, 0); got != "AHOMEni你" {
		t.Fatalf("value after committed Chinese text = %q, want AHOMEni你", got)
	}
	if got := formsField(t, lib, instance, 0, 0); uint32(got)&formsStateChanged == 0 {
		t.Fatalf("flags after committed text = %#x, want changed", got)
	}
}

type formsParityState struct {
	Labels []string
	Hits   []string
	Nodes  []string
	Focus  string
}

func formsParityObserve(t *testing.T, driver *app.Driver) formsParityState {
	t.Helper()
	snap := driver.Snapshot()
	state := formsParityState{Focus: focusedLabel(snap)}
	for _, label := range snap.Labels {
		state.Labels = append(state.Labels, label.Value+fmt.Sprintf("@%.1f,%.1f,%.1f,%.1f", label.Bounds.X, label.Bounds.Y, label.Bounds.Width, label.Bounds.Height))
	}
	for _, hit := range snap.Hits {
		if hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
			continue
		}
		state.Hits = append(state.Hits, fmt.Sprintf("%s|%s|%v|%v|%v|%.1f,%.1f,%.1f,%.1f",
			hit.Label, hit.Value, hit.Role, hit.Focusable, hit.Disabled,
			hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height))
	}
	for _, node := range driver.Accessibility() {
		state.Nodes = append(state.Nodes, fmt.Sprintf("%s|%s|%s|%v|%v|%v|%.1f,%.1f,%.1f,%.1f",
			node.Role, node.Label, node.Value, node.Focused, node.Focusable, node.Multiline,
			node.Bounds.X, node.Bounds.Y, node.Bounds.Width, node.Bounds.Height))
	}
	return state
}

func TestFormsParityWithGoControls(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	cDriver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})

	var display, bio ui.Field
	display.SetText("Ada")
	bio.SetText("Hello")
	goSubmit, goSubmitted, goCancel := 0, 0, 0
	goDriver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			ui.Memo(func() {
				box := ui.TextField(&display, "Display name", "Your name")
				if box.Submitted() {
					goSubmitted++
				}
				box.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
					if event.Release || event.Text != "" || event.Modifiers != 0 {
						return gfx.EventResult{}
					}
					if event.Key == gfx.KeyEnter {
						goSubmit++
					}
					if event.Key == gfx.KeyEscape {
						goCancel++
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					return gfx.EventResult{}
				})
				ui.TextArea(&bio, "Bio", "Say hi")
			}).Grow(1)
		})
	})

	// Both pages start from the same value, so Changed() is not counted on
	// the first Go render (the fields are set before their first declaration).
	compare := func(step string) {
		t.Helper()
		cState := formsParityObserve(t, cDriver)
		goState := formsParityObserve(t, goDriver)
		if fmt.Sprint(cState) != fmt.Sprint(goState) {
			t.Fatalf("parity after %s:\n C  %+v\n Go %+v", step, cState, goState)
		}
	}
	compare("initial")
	click := func(step, label string) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			hit := hitOf(t, driver.Snapshot(), label)
			center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
			if err := driver.Click(center.X, center.Y); err != nil {
				t.Fatalf("%s Click: %v", step, err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatalf("%s Paint: %v", step, err)
			}
		}
		compare(step)
	}
	key := func(step string, code gfx.Key, mods gfx.Modifiers) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			if err := driver.Key(code, mods); err != nil {
				t.Fatalf("%s Key: %v", step, err)
			}
		}
		compare(step)
	}
	typeText := func(step, text string) {
		t.Helper()
		for _, driver := range []*app.Driver{cDriver, goDriver} {
			if err := driver.Type(text); err != nil {
				t.Fatalf("%s Type: %v", step, err)
			}
		}
		compare(step)
	}

	click("click", "Display name")
	typeText("type", "!")
	key("tab", gfx.KeyTab, 0)
	typeText("bio type", " b")
	key("shift tab", gfx.KeyTab, gfx.ModifierShift)
	key("enter", gfx.KeyEnter, 0)
	key("escape", gfx.KeyEscape, 0)

	if formsStat(t, lib, instance, 0) != goSubmit || goSubmit != 1 {
		t.Fatalf("submit callbacks: C=%d Go=%d, want 1", formsStat(t, lib, instance, 0), goSubmit)
	}
	if formsStat(t, lib, instance, 14) != 1 || goSubmitted < 1 {
		t.Fatalf("Submitted state: C saw=%d Go=%d, want at least 1", formsStat(t, lib, instance, 14), goSubmitted)
	}
	if formsStat(t, lib, instance, 3) != goCancel || goCancel != 1 {
		t.Fatalf("cancel callbacks: C=%d Go=%d, want 1", formsStat(t, lib, instance, 3), goCancel)
	}
	if got := formsText(t, lib, instance, 0); got != display.Text() || got != "Ada!" {
		t.Fatalf("display value: C=%q Go=%q, want Ada!", got, display.Text())
	}
	if got := formsText(t, lib, instance, 1); got != bio.Text() || got != "Hello b" {
		t.Fatalf("bio value: C=%q Go=%q, want Hello b", got, bio.Text())
	}
}

func TestFormsTextRejectsBadArgsAndStopsCallbacks(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	invalid := []uint32{1, 2, 4, 16, 32, 64, 128, 256, 512, 1024}
	for _, probe := range invalid {
		formsCall(t, lib, "viva_forms_set_probe", instance, uint64(probe), 0)
		slot.Invalidate()
		if err := driver.Paint(); err != nil {
			t.Fatalf("Paint probe %d: %v", probe, err)
		}
		if got := formsStat(t, lib, instance, 11); got != int(capi.StatusInvalidArg) {
			t.Fatalf("probe %d status = %s, want invalid arg", probe, capi.Status(got))
		}
	}
	formsCall(t, lib, "viva_forms_set_probe", instance, 8, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint stale probe: %v", err)
	}
	if got := formsStat(t, lib, instance, 11); got != int(capi.StatusStaleCtx) {
		t.Fatalf("stale generation status = %s, want stale ctx", capi.Status(got))
	}
	formsCall(t, lib, "viva_forms_set_probe", instance, 0, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after probes: %v", err)
	}

	// Disabling unloads the plugin: no edit callback reaches it again.
	hit := hitOf(t, driver.Snapshot(), "Display name")
	center := gfx.Point{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2}
	if err := driver.Click(center.X, center.Y); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	formsCall(t, lib, "viva_forms_reset_stats", instance, 0, 0)
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatalf("Enter after disable: %v", err)
	}
	if formsStat(t, lib, instance, 0) != 0 || formsStat(t, lib, instance, 3) != 0 {
		t.Fatalf("edit callbacks after disable: submit=%d cancel=%d",
			formsStat(t, lib, instance, 0), formsStat(t, lib, instance, 3))
	}
}

const choiceChecked = uint32(1 << 2)
const choiceChanged = uint32(1 << 1)

func newFormsColumn(slot *capi.Instance) func() {
	return func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	}
}

func TestFormsBridgesSurviveControlledSymbolStackGrowth(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, newFormsColumn(slot))
	driver.SetClipboard("host 剪贴板")

	formsSymbolGrowthHook = func() { formsGrowStack(32) }
	defer func() { formsSymbolGrowthHook = nil }()

	if got := formsText(t, lib, instance, 0); got != "Ada" {
		t.Fatalf("text slot 0 after symbol stack growth = %q, want Ada", got)
	}
	if got := formsText(t, lib, instance, 1); got != "Hello" {
		t.Fatalf("text slot 1 after symbol stack growth = %q, want Hello", got)
	}
	status, got := formsClipboardRun(t, lib, slot, driver, 2, "")
	if status != 0 || got != "host 剪贴板" {
		t.Fatalf("clipboard get after symbol stack growth = status %s text %q", capi.Status(status), got)
	}
	status, _ = formsClipboardRun(t, lib, slot, driver, 1, "插件 copy")
	if status != 0 || driver.Clipboard() != "插件 copy" {
		t.Fatalf("clipboard set after symbol stack growth = status %s clipboard %q", capi.Status(status), driver.Clipboard())
	}
	status, got = formsClipboardRun(t, lib, slot, driver, 2, "")
	if status != 0 || got != "插件 copy" {
		t.Fatalf("clipboard get after set and symbol stack growth = status %s text %q", capi.Status(status), got)
	}
}

// TestListRowFormControlsHaveIndependentState verifies that form controls
// declared with the same local key in distinct List rows keep independent host
// form cells (text, selection and checkbox state).
func TestListRowFormControlsHaveIndependentState(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	if st := formsCall(t, lib, "viva_forms_set_scene", instance, 3, 0); st != 0 {
		t.Fatalf("set scene 3: %s", capi.Status(st))
	}
	driver := openFormsDriver(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.Draw() })
	})
	snap := driver.Snapshot()
	if !hasLabel(snap, "r0:row0|s:4-4|c:0") || !hasLabel(snap, "r1:row1|s:4-4|c:0") {
		t.Fatalf("initial list row form labels unexpected: %v", labels(snap))
	}

	// Edit row 0's text field and toggle row 0's checkbox.
	r0Input := hitOf(t, snap, "Row 0 input")
	if err := driver.Click(r0Input.Bounds.X+r0Input.Bounds.Width/2, r0Input.Bounds.Y+r0Input.Bounds.Height/2); err != nil {
		t.Fatalf("click row 0 input: %v", err)
	}
	if err := driver.Type("A"); err != nil {
		t.Fatalf("type row 0: %v", err)
	}
	r0Check := hitOf(t, driver.Snapshot(), "Row 0 check")
	if err := driver.Click(r0Check.Bounds.X+r0Check.Bounds.Width/2, r0Check.Bounds.Y+r0Check.Bounds.Height/2); err != nil {
		t.Fatalf("click row 0 check: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after row 0 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "r0:row0A|s:5-5|c:1") {
		t.Fatalf("row 0 did not update independently: %v", labels(snap))
	}
	if !hasLabel(snap, "r1:row1|s:4-4|c:0") {
		t.Fatalf("row 1 was corrupted by row 0 edit: %v", labels(snap))
	}

	// Edit row 1's text field and select all (or move caret) to verify independent selection too.
	r1Input := hitOf(t, snap, "Row 1 input")
	if err := driver.Click(r1Input.Bounds.X+r1Input.Bounds.Width/2, r1Input.Bounds.Y+r1Input.Bounds.Height/2); err != nil {
		t.Fatalf("click row 1 input: %v", err)
	}
	if err := driver.Type("BC"); err != nil {
		t.Fatalf("type row 1: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after row 1 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "r0:row0A|s:5-5|c:1") {
		t.Fatalf("row 0 was corrupted by row 1 edit: %v", labels(snap))
	}
	if !hasLabel(snap, "r1:row1BC|s:6-6|c:0") {
		t.Fatalf("row 1 did not update independently: %v", labels(snap))
	}
}

func TestFormModifiersBelongToDeclaredControl(t *testing.T) {
	for kind := 0; kind < 7; kind++ {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			lib := openFormsLibrary(t)
			slot := formsMount(t, lib)
			instance := slot.InstancePointer()
			formsCall(t, lib, "viva_forms_set_scene", instance, uint64(10+kind), 0)
			driver := openFormsDriver(t, func() { ui.Column().Fill().Gap(12).Children(func() { slot.Draw() }) })
			if got := formsCall(t, lib, "viva_forms_modifier_stat", instance, 0, 0); got != 0 {
				t.Fatalf("declaration: %d", got)
			}
			if got := formsCall(t, lib, "viva_forms_modifier_stat", instance, 1, 0); got != 240 {
				t.Fatalf("paint width %d, want target width 240 (sibling is 77)", got)
			}
			if kind < 4 {
				target := hitOf(t, driver.Snapshot(), "Modifier target")
				if err := driver.Move(target.Bounds.X+target.Bounds.Width/2, target.Bounds.Y+target.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				found := false
				for _, l := range driver.Snapshot().Labels {
					if l.Layer == ui.TooltipLayer && l.Value == "Form tip" {
						found = true
					}
				}
				if !found {
					t.Fatal("tooltip missing from target control")
				}
			}
		})
	}
}

func TestRejectedFormsConsumeModifiers(t *testing.T) {
	for kind := 0; kind < 7; kind++ {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			lib := openFormsLibrary(t)
			slot := formsMount(t, lib)
			instance := slot.InstancePointer()
			formsCall(t, lib, "viva_forms_set_scene", instance, uint64(20+kind), 0)
			driver := openFormsDriver(t, func() { ui.Column().Fill().Gap(12).Children(func() { slot.Draw() }) })
			if got := formsCall(t, lib, "viva_forms_modifier_stat", instance, 0, 0); capi.Status(got) != capi.StatusInvalidArg {
				t.Fatalf("rejected declaration: %d", got)
			}
			if got := formsCall(t, lib, "viva_forms_modifier_stat", instance, 1, 0); got != 0 {
				t.Fatalf("rejected draw leaked to sibling: width %d", got)
			}
			sibling := hitOf(t, driver.Snapshot(), "Following")
			if err := driver.Move(sibling.Bounds.X+sibling.Bounds.Width/2, sibling.Bounds.Y+sibling.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			for _, l := range driver.Snapshot().Labels {
				if l.Layer == ui.TooltipLayer && l.Value == "Form tip" {
					t.Fatal("rejected tooltip leaked to sibling")
				}
			}
		})
	}
}
