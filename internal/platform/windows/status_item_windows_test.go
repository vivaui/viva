package windows

import (
	"syscall"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// Version 4 icons have no standard tooltip unless the shell is asked for one:
// Windows suppresses it in that mode, and the application is expected to draw
// its own. The icon must name itself, or hovering it shows nothing at all.
func TestStatusItemAsksTheShellForTheStandardTooltip(t *testing.T) {
	application := &windowsApplication{status: &statusState{window: 1}}
	item := &statusItem{application: application, tooltip: "Motty"}
	data := item.data()
	if data.Flags&notifyShowTip == 0 {
		t.Fatal("the status item does not ask for the standard tooltip that version 4 suppresses")
	}
	if got := syscall.UTF16ToString(data.Tip[:]); got != "Motty" {
		t.Fatalf("tip = %q, want the tooltip text", got)
	}
}

func TestStatusPreviewClearsAndRestoresTheShellTooltip(t *testing.T) {
	application := &windowsApplication{status: &statusState{window: 1}}
	item := &statusItem{application: application, tooltip: "Unread conversations"}
	item.hover = func(platform.StatusHover) {}
	for _, text := range []string{"Unread conversations", "New sender"} {
		item.tooltip = text
		data := item.data()
		if data.Flags&notifyTip == 0 || data.Flags&notifyShowTip != 0 || data.Tip[0] != 0 {
			t.Fatalf("preview must send NIF_TIP and an empty szTip: flags=%#x tip=%q", data.Flags, syscall.UTF16ToString(data.Tip[:]))
		}
	}
	item.hover = nil
	data := item.data()
	if data.Flags&notifyTip == 0 || data.Flags&notifyShowTip == 0 || syscall.UTF16ToString(data.Tip[:]) != "New sender" {
		t.Fatalf("disabling preview did not restore the current tooltip: flags=%#x tip=%q", data.Flags, syscall.UTF16ToString(data.Tip[:]))
	}
}

func TestStatusPreviewDisableDoesNotRequireVersion4(t *testing.T) {
	item := &statusItem{}
	if item.SetHover(func(platform.StatusHover) {}) {
		t.Fatal("a shell without version 4 unexpectedly accepted native hover")
	}
	if !item.SetHover(nil) || !item.SetHover(nil) {
		t.Fatal("disabling an unsupported hover must still succeed")
	}
	item.removed.Store(true)
	if item.SetHover(nil) {
		t.Fatal("a removed item unexpectedly accepted a setter")
	}
}

// Exercise the notification dispatcher, not only its button decoder. A menu
// must not swallow primary activation when the application also has a callback.
func TestStatusNotificationRoutesActivationAndContextMenu(t *testing.T) {
	for _, test := range []struct {
		name                    string
		callback, menu, removed bool
		events                  []uint32
		wantClicks, wantMenus   int
		wantButton              gfx.PointerButton
	}{
		{"left with callback and menu", true, true, false, []uint32{0x0201, 0x0202, ninSelect}, 1, 0, gfx.PointerButtonPrimary},
		{"left double click with callback and menu", true, true, false, []uint32{wmLButtonDblClk, 0x0202}, 1, 0, gfx.PointerButtonPrimary},
		{"left single then double click with callback and menu", true, true, false, []uint32{0x0201, 0x0202, ninSelect, wmLButtonDblClk, 0x0202}, 2, 0, gfx.PointerButtonPrimary},
		{"keyboard activation", true, true, false, []uint32{ninKeySelect}, 1, 0, gfx.PointerButtonPrimary},
		{"right with callback and menu", true, true, false, []uint32{0x0204, 0x0205, wmContextMenu}, 0, 1, gfx.PointerButtonNone},
		{"left menu only", false, true, false, []uint32{ninSelect}, 0, 1, gfx.PointerButtonNone},
		{"right menu only", false, true, false, []uint32{wmContextMenu}, 0, 1, gfx.PointerButtonNone},
		{"left callback only", true, false, false, []uint32{ninSelect}, 1, 0, gfx.PointerButtonPrimary},
		{"right callback only", true, false, false, []uint32{wmContextMenu}, 1, 0, gfx.PointerButtonSecondary},
		{"no handlers", false, false, false, []uint32{ninSelect, wmContextMenu}, 0, 0, gfx.PointerButtonNone},
		{"removed", true, true, true, []uint32{ninSelect, wmContextMenu}, 0, 0, gfx.PointerButtonNone},
		{"hover", true, true, false, []uint32{0x0200}, 0, 0, gfx.PointerButtonNone},
	} {
		t.Run(test.name, func(t *testing.T) {
			clicks, menus := 0, 0
			button := gfx.PointerButtonNone
			item := &statusItem{id: 2}
			item.removed.Store(test.removed)
			if test.callback {
				item.onClick = func(click platform.StatusClick) { clicks++; button = click.Button }
			}
			if test.menu {
				item.menu = func() []platform.MenuItem { menus++; return nil }
			}
			status := &statusState{items: map[uint32]*statusItem{2: item}}
			for _, event := range test.events {
				status.notified(0, 0, uintptr(2<<16|event))
			}
			if clicks != test.wantClicks || menus != test.wantMenus || button != test.wantButton {
				t.Fatalf("clicks=%d menus=%d button=%v, want %d/%d/%v", clicks, menus, button, test.wantClicks, test.wantMenus, test.wantButton)
			}
		})
	}
}

func BenchmarkStatusPrimaryNotification(b *testing.B) {
	item := &statusItem{id: 2, onClick: func(platform.StatusClick) {}, menu: func() []platform.MenuItem { return nil }}
	status := &statusState{items: map[uint32]*statusItem{2: item}}
	b.ReportAllocs()
	for b.Loop() {
		status.notified(0, 0, 2<<16|ninSelect)
	}
}

// A single click arrives as several messages; exactly one of them may count, or
// a panel that a click opens is closed again by the same click.
func TestStatusMessagesOfOneClickCountOnce(t *testing.T) {
	const (
		leftUp   = 0x0202
		rightUp  = 0x0205
		moveOver = 0x0200
	)
	leftClick := []uint32{leftUp, ninSelect}
	rightClick := []uint32{rightUp, wmContextMenu}
	count := func(messages []uint32) (primary, secondary int) {
		for _, message := range messages {
			if button, ok := statusButton(message); ok {
				if button == gfx.PointerButtonPrimary {
					primary++
				} else {
					secondary++
				}
			}
		}
		return primary, secondary
	}
	if primary, secondary := count(leftClick); primary != 1 || secondary != 0 {
		t.Fatalf("a left click counted %d primary and %d secondary", primary, secondary)
	}
	if primary, secondary := count(rightClick); primary != 0 || secondary != 1 {
		t.Fatalf("a right click counted %d primary and %d secondary", primary, secondary)
	}
	// The keyboard sends only the select and context-menu messages.
	if primary, _ := count([]uint32{ninKeySelect}); primary != 1 {
		t.Fatal("selecting the icon from the keyboard did nothing")
	}
	// Double-click arrives as WM_LBUTTONDBLCLK without a second NIN_SELECT.
	if primary, secondary := count([]uint32{wmLButtonDblClk, leftUp}); primary != 1 || secondary != 0 {
		t.Fatalf("a left double click counted %d primary and %d secondary", primary, secondary)
	}
	if primary, secondary := count([]uint32{moveOver, 0x0201, 0x0204}); primary+secondary != 0 {
		t.Fatal("a message that is not a click counted as one")
	}
}

func TestTaskbarCreatedInvalidatesTheNotificationCarrier(t *testing.T) {
	const (
		statusWindow = uintptr(0x101)
		hostWindow   = uintptr(0x202)
		taskbarEvent = uint32(0x8000c123)
	)
	status := &statusState{
		window:         statusWindow,
		taskbarCreated: taskbarEvent,
		items:          make(map[uint32]*statusItem),
	}
	statusStates.Store(statusWindow, status)
	defer statusStates.Delete(statusWindow)

	previousCall := callNotifyIcon
	operation := ^uintptr(0)
	callNotifyIcon = func(operationHint uintptr, data *notifyIconData) (uintptr, uintptr, error) {
		operation = operationHint
		return 1, 0, nil
	}
	defer func() { callNotifyIcon = previousCall }()

	notificationMu.Lock()
	previousAdded, previousWindow := notificationAdded, notificationWindow
	notificationAdded, notificationWindow = true, hostWindow
	notificationMu.Unlock()
	defer func() {
		notificationMu.Lock()
		notificationAdded, notificationWindow = previousAdded, previousWindow
		notificationMu.Unlock()
	}()

	if result := statusProc(statusWindow, uintptr(taskbarEvent), 0, 0); result != 0 {
		t.Fatalf("TaskbarCreated returned %#x", result)
	}
	notificationMu.Lock()
	defer notificationMu.Unlock()
	if notificationAdded || notificationWindow != 0 {
		t.Fatalf("notification carrier survived TaskbarCreated: added=%v window=%#x", notificationAdded, notificationWindow)
	}
	if operation != notifyDelete {
		t.Fatalf("TaskbarCreated operation = %d, want NIM_DELETE", operation)
	}
}

func TestNotificationModifyFailureRetriesAdd(t *testing.T) {
	const host = uintptr(0x303)
	previousCall := callNotifyIcon
	operations := make([]uintptr, 0, 2)
	callNotifyIcon = func(operation uintptr, data *notifyIconData) (uintptr, uintptr, error) {
		operations = append(operations, operation)
		if operation == notifyModify {
			return 0, 0, syscall.EINVAL
		}
		return 1, 0, nil
	}
	defer func() { callNotifyIcon = previousCall }()

	notificationMu.Lock()
	previousAdded, previousWindow := notificationAdded, notificationWindow
	notificationAdded, notificationWindow = true, host
	notificationMu.Unlock()
	defer func() {
		notificationMu.Lock()
		notificationAdded, notificationWindow = previousAdded, previousWindow
		notificationMu.Unlock()
	}()

	data := notificationIconData(host, 7, "Motty", "Motty is still running")
	if err := sendNotificationIcon(&data); err != nil {
		t.Fatal(err)
	}
	if len(operations) != 3 || operations[0] != notifyModify || operations[1] != notifyDelete || operations[2] != notifyAdd {
		t.Fatalf("notification operations = %v, want [NIM_MODIFY NIM_DELETE NIM_ADD]", operations)
	}
	notificationMu.Lock()
	defer notificationMu.Unlock()
	if !notificationAdded || notificationWindow != host {
		t.Fatalf("recreated carrier was not recorded: added=%v window=%#x", notificationAdded, notificationWindow)
	}
}

// A modify that fails while the shell still holds the carrier, followed by an
// add that fails over it, must not wedge the carrier: the next notification
// deletes the leftover instead of adding over it again, which would fail
// forever, and the shell restart would be the only way out.
func TestNotificationCarrierRecoversAfterAModifyAndAddFailure(t *testing.T) {
	const host = uintptr(0x404)
	previousCall := callNotifyIcon
	var operations []uintptr
	failAdds := true
	callNotifyIcon = func(operation uintptr, data *notifyIconData) (uintptr, uintptr, error) {
		operations = append(operations, operation)
		switch {
		case operation == notifyModify, operation == notifyAdd && failAdds:
			return 0, 0, syscall.EINVAL
		}
		return 1, 0, nil
	}
	defer func() { callNotifyIcon = previousCall }()

	notificationMu.Lock()
	previousAdded, previousWindow := notificationAdded, notificationWindow
	notificationAdded, notificationWindow = true, host
	notificationMu.Unlock()
	defer func() {
		notificationMu.Lock()
		notificationAdded, notificationWindow = previousAdded, previousWindow
		notificationMu.Unlock()
	}()

	data := notificationIconData(host, 7, "Motty", "Motty is still running")
	if err := sendNotificationIcon(&data); err == nil {
		t.Fatal("a failed add reported success")
	}
	notificationMu.Lock()
	if notificationAdded || notificationWindow != host {
		notificationMu.Unlock()
		t.Fatalf("a failed add forgot the window it may still be under: added=%v window=%#x", notificationAdded, notificationWindow)
	}
	notificationMu.Unlock()

	failAdds = false
	if err := sendNotificationIcon(&data); err != nil {
		t.Fatal(err)
	}
	want := []uintptr{notifyModify, notifyDelete, notifyAdd, notifyDelete, notifyAdd}
	if len(operations) != len(want) {
		t.Fatalf("notification operations = %v, want %v", operations, want)
	}
	for i := range want {
		if operations[i] != want[i] {
			t.Fatalf("notification operations = %v, want %v", operations, want)
		}
	}
	notificationMu.Lock()
	defer notificationMu.Unlock()
	if !notificationAdded || notificationWindow != host {
		t.Fatalf("the carrier did not recover: added=%v window=%#x", notificationAdded, notificationWindow)
	}
}

func TestIconMaskBitsMarksTransparentPixelsAndPadsToWord(t *testing.T) {
	// Fully transparent 16x16 icon (e.g. blank blinking tray frame) must set
	// every pixel bit in the 1bpp AND mask so Windows does not render black.
	blank := make([]byte, 16*16*4)
	blankMask := iconMaskBits(16, blank)
	if len(blankMask) != 16*2 {
		t.Fatalf("16x16 mask length = %d, want 32", len(blankMask))
	}
	for i, b := range blankMask {
		if b != 0xff {
			t.Fatalf("16x16 blank mask byte %d = %#02x, want 0xff", i, b)
		}
	}

	// Non-multiple-of-16 size (3x3) must pad each scan line to 2 bytes (1 WORD)
	// and set only alpha==0 pixels, MSB first.
	rgba := []byte{
		0, 0, 0, 0, 255, 0, 0, 255, 0, 0, 0, 0, // row 0: transparent, opaque, transparent -> 1010_0000 = 0xa0
		10, 20, 30, 1, 0, 0, 0, 0, 40, 50, 60, 255, // row 1: opaque, transparent, opaque -> 0100_0000 = 0x40
		1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 0, // row 2: opaque, opaque, transparent -> 0010_0000 = 0x20
	}
	got := iconMaskBits(3, rgba)
	want := []byte{0xa0, 0x00, 0x40, 0x00, 0x20, 0x00}
	if len(got) != len(want) {
		t.Fatalf("3x3 mask length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("3x3 mask[%d] = %#02x, want %#02x", i, got[i], want[i])
		}
	}
}

func TestFillIconPixelsConvertsBGRAAndZeroesTransparentRGB(t *testing.T) {
	rgba := []byte{
		10, 20, 30, 255, // opaque
		99, 88, 77, 0, // transparent with non-zero RGB
	}
	dst := make([]byte, len(rgba))
	fillIconPixels(dst, rgba)
	want := []byte{
		30, 20, 10, 255,
		0, 0, 0, 0,
	}
	for i := range want {
		if dst[i] != want[i] {
			t.Fatalf("dst[%d] = %d, want %d", i, dst[i], want[i])
		}
	}
}
