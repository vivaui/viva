//go:build darwin || linux

package capi_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/capi"
)

const (
	formsProbeRepeatClipboard  = uint32(1 << 25)
	formsProbeFailDraw         = uint32(1 << 26)
	formsProbeRepeatTextOutput = uint32(1 << 27)
	formsProbeClipboardFlood   = uint32(1 << 28)
)

func TestFormsBorrowOutputsStayPinnedForWholeDraw(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, newFormsColumn(slot))
	driver.SetClipboard("host 剪贴板")

	// Two clipboard reads in one draw must both stay readable after the second
	// call returns and must not alias each other.
	formsCall(t, lib, "viva_forms_set_probe", instance, uint64(formsProbeRepeatClipboard), 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint repeated clipboard read: %v", err)
	}
	if got := formsStat(t, lib, instance, 11); got != 0 {
		t.Fatalf("repeated clipboard status = %s", capi.Status(got))
	}
	if got := formsStat(t, lib, instance, 15); got != 0 {
		t.Fatalf("repeated clipboard second status = %s", capi.Status(got))
	}
	if got := formsStat(t, lib, instance, 16); got != 1 {
		t.Fatalf("repeated clipboard snapshots aliased: distinct=%d", got)
	}
	if got := formsStat(t, lib, instance, 17); got != 1 {
		t.Fatalf("first clipboard snapshot changed after second read: equal=%d", got)
	}
	if got := formsStat(t, lib, instance, 18); got != 1 {
		t.Fatalf("second clipboard read failed: ok=%d", got)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after draw = %d, want 0", got)
	}

	// A text field output snapshot must survive an inner clipboard read that
	// returns later in the same draw callback.
	formsCall(t, lib, "viva_forms_set_probe", instance, uint64(formsProbeRepeatTextOutput), 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint text output then clipboard read: %v", err)
	}
	if got := formsStat(t, lib, instance, 11); got != 0 {
		t.Fatalf("text output status = %s", capi.Status(got))
	}
	if got := formsStat(t, lib, instance, 15); got != 0 {
		t.Fatalf("inner clipboard status = %s", capi.Status(got))
	}
	if got := formsStat(t, lib, instance, 16); got != 1 {
		t.Fatalf("text output and clipboard snapshots aliased: distinct=%d", got)
	}
	if got := formsStat(t, lib, instance, 17); got != 1 {
		t.Fatalf("text output snapshot changed after inner call: intact=%d", got)
	}
	if got := formsStat(t, lib, instance, 18); got != 1 {
		t.Fatalf("inner clipboard read failed: ok=%d", got)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after text draw = %d, want 0", got)
	}

	formsCall(t, lib, "viva_forms_set_probe", instance, 0, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after borrow probes: %v", err)
	}
	if got := formsText(t, lib, instance, 0); got != "Ada" {
		t.Fatalf("display after borrow probes = %q, want Ada", got)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after normal draw = %d, want 0", got)
	}
}

func TestFormsClipboardSnapshotCountLimit(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, newFormsColumn(slot))
	driver.SetClipboard("snapshot")

	formsCall(t, lib, "viva_forms_set_probe", instance, uint64(formsProbeClipboardFlood), 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint clipboard flood: %v", err)
	}
	if got := formsStat(t, lib, instance, 19); got != 256 {
		t.Fatalf("successful clipboard snapshots in one draw = %d, want 256", got)
	}
	if got := formsStat(t, lib, instance, 11); capi.Status(got) != capi.StatusLimit {
		t.Fatalf("clipboard flood final status = %s, want LIMIT", capi.Status(got))
	}
	if got := formsStat(t, lib, instance, 15); capi.Status(got) != capi.StatusLimit {
		t.Fatalf("clipboard flood recorded status = %s, want LIMIT", capi.Status(got))
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after rejected flood = %d, want 0", got)
	}

	formsCall(t, lib, "viva_forms_set_probe", instance, 0, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after clipboard flood: %v", err)
	}
	if got := formsText(t, lib, instance, 0); got != "Ada" {
		t.Fatalf("display after clipboard flood = %q, want Ada", got)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after recovery = %d, want 0", got)
	}
}

func TestFormsBorrowReleasedOnFailureExitAndDisable(t *testing.T) {
	lib := openFormsLibrary(t)
	slot := formsMount(t, lib)
	instance := slot.InstancePointer()
	driver := openFormsDriver(t, newFormsColumn(slot))
	driver.SetClipboard("failure snapshot")

	formsCall(t, lib, "viva_forms_set_probe", instance, uint64(formsProbeFailDraw), 0)
	slot.Invalidate()
	_ = driver.Paint()
	if slot.Active() {
		t.Fatal("slot stayed active after draw returned an error")
	}
	if got := formsStat(t, lib, instance, 17); got != 1 {
		t.Fatalf("clipboard read before draw failure did not succeed: %d", got)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after failed draw = %d, want 0", got)
	}
	if err := capi.LastError(); err == nil || !strings.Contains(err.Error(), "plugin draw returned INTERNAL") {
		t.Fatalf("LastError = %v, want plugin draw returned INTERNAL", err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable after failed draw: %v", err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after idempotent disable = %d, want 0", got)
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("Close after failed draw: %v", err)
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after idempotent close = %d, want 0", got)
	}

	// A normal slot that borrowed outputs in its last draw releases them on
	// Disable without waiting for another paint.
	slot2 := formsMount(t, lib)
	instance2 := slot2.InstancePointer()
	driver2 := openFormsDriver(t, newFormsColumn(slot2))
	driver2.SetClipboard("disable snapshot")
	formsCall(t, lib, "viva_forms_set_probe", instance2, uint64(formsProbeRepeatClipboard), 0)
	slot2.Invalidate()
	if err := driver2.Paint(); err != nil {
		t.Fatalf("Paint before disable: %v", err)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins before disable = %d, want 0", got)
	}
	if err := slot2.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := slot2.Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
	if got := capi.LiveBorrowPinsForTest(); got != 0 {
		t.Fatalf("live borrow pins after disable = %d, want 0", got)
	}
}
