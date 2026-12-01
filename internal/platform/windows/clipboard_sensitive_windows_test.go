//go:build windows

package windows

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestSensitiveClipboardFormatsAreDistinctRegisteredIDs(t *testing.T) {
	excludeMonitor, history, cloud := sensitiveClipboardFormats()
	if excludeMonitor == 0 || history == 0 || cloud == 0 {
		t.Fatalf("formats = (%d, %d, %d), want all non-zero", excludeMonitor, history, cloud)
	}
	if excludeMonitor == history || excludeMonitor == cloud || history == cloud {
		t.Fatalf("formats collided: (%d, %d, %d)", excludeMonitor, history, cloud)
	}
}

func TestClearClipboardAtSequenceSkipsZeroAndMismatchedSequenceWithoutOpening(t *testing.T) {
	previous := clipboardSequence
	t.Cleanup(func() { clipboardSequence = previous })

	var current uint32 = 42
	clipboardSequence = func() uint32 { return current }

	if cleared, err := clearClipboardAtSequence(0); err != nil || cleared {
		t.Fatalf("zero sequence: cleared=%v err=%v, want false, nil", cleared, err)
	}
	if cleared, err := clearClipboardAtSequence(41); err != nil || cleared {
		t.Fatalf("stale sequence: cleared=%v err=%v, want false, nil", cleared, err)
	}
}

func TestSetSensitiveClipboardTextRoundTripAndSequenceClear(t *testing.T) {
	if os.Getenv("VIVA_WINDOWS_CLIPBOARD") == "" {
		t.Skip("set VIVA_WINDOWS_CLIPBOARD=1 to overwrite the real clipboard")
	}
	t.Cleanup(func() { _ = SetClipboardText("") })

	clearFn, err := SetSensitiveClipboardText("s3cret-value-中")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ClipboardText()
	if err != nil || got != "s3cret-value-中" {
		t.Fatalf("ClipboardText = %q, %v, want secret", got, err)
	}

	excludeMonitor, history, cloud := sensitiveClipboardFormats()
	readFormat := func(format uintptr) ([]byte, error) {
		lockClipboardThread()
		defer unlockClipboardThread()
		if err := openClipboardForWrite(0); err != nil {
			return nil, err
		}
		defer closeClipboard.Call()
		return clipboardBytes(format, 16)
	}
	for name, format := range map[string]uintptr{
		"ExcludeClipboardContentFromMonitorProcessing": excludeMonitor,
		"CanIncludeInClipboardHistory":                 history,
		"CanUploadToCloudClipboard":                    cloud,
	} {
		if available, _, _ := clipboardFormatAvailable.Call(format); available == 0 {
			t.Fatalf("missing concealment format %s", name)
		}
		block, readErr := readFormat(format)
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		if len(block) < 4 || binary.LittleEndian.Uint32(block[:4]) != 0 {
			t.Fatalf("%s DWORD = %v, want 0", name, block)
		}
	}

	// Unchanged clipboard: clear empties it and reports true.
	cleared, err := clearFn()
	if err != nil || !cleared {
		t.Fatalf("clear unchanged: cleared=%v err=%v, want true, nil", cleared, err)
	}
	if got, err := ClipboardText(); err != nil || got != "" {
		t.Fatalf("after clear: text=%q err=%v, want empty", got, err)
	}

	// Replaced clipboard: clear leaves the newer copy intact and reports false.
	clearFn2, err := SetSensitiveClipboardText("ephemeral")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetClipboardText("user copied later"); err != nil {
		t.Fatal(err)
	}
	if available, _, _ := clipboardFormatAvailable.Call(excludeMonitor); available != 0 {
		t.Fatal("plain copy kept sensitive monitor exclusion format")
	}
	cleared, err = clearFn2()
	if err != nil || cleared {
		t.Fatalf("clear after replacement: cleared=%v err=%v, want false, nil", cleared, err)
	}
	if got, err := ClipboardText(); err != nil || got != "user copied later" {
		t.Fatalf("clipboard after skipped clear = %q, %v", got, err)
	}
}
