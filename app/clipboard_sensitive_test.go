//go:build darwin || windows || linux

package app

import (
	"path/filepath"
	"testing"
)

func TestDriverSensitiveClipboardMarksAndClearsOnlyWhenUnchanged(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	clearFn, err := SetSensitiveClipboardText("s3cret-pass-中")
	if err != nil {
		t.Fatal(err)
	}
	if !driver.ClipboardSensitive() {
		t.Fatal("driver clipboard is not marked sensitive")
	}
	if got, err := ClipboardText(); err != nil || got != "s3cret-pass-中" {
		t.Fatalf("ClipboardText = %q, %v, want secret", got, err)
	}

	// First clear while unchanged empties the clipboard and clears the sensitive flag.
	cleared, err := clearFn()
	if err != nil || !cleared {
		t.Fatalf("first clear: cleared=%v err=%v, want true, nil", cleared, err)
	}
	if driver.ClipboardSensitive() || driver.Clipboard() != "" {
		t.Fatalf("after clear: sensitive=%v text=%q, want false / empty", driver.ClipboardSensitive(), driver.Clipboard())
	}

	// Calling the same clear function again is a no-op, even if new text was copied.
	if err := SetClipboardText("keep me"); err != nil {
		t.Fatal(err)
	}
	if cleared, err := clearFn(); err != nil || cleared || driver.Clipboard() != "keep me" {
		t.Fatalf("second clear call: cleared=%v err=%v text=%q", cleared, err, driver.Clipboard())
	}

	// Every kind of subsequent clipboard write invalidates the pending clear handle.
	replacements := []struct {
		name    string
		replace func()
		check   func() bool
	}{
		{
			name:    "plain text",
			replace: func() { _ = SetClipboardText("plain") },
			check:   func() bool { return driver.Clipboard() == "plain" },
		},
		{
			name:    "external driver write",
			replace: func() { driver.SetClipboard("from another app") },
			check:   func() bool { return driver.Clipboard() == "from another app" },
		},
		{
			name:    "rich html",
			replace: func() { _ = SetClipboardHTML("<b>rich</b>", "rich") },
			check:   func() bool { return driver.ClipboardHTML() == "<b>rich</b>" && driver.Clipboard() == "rich" },
		},
		{
			name:    "image",
			replace: func() { _ = driver.SetClipboardImage(onePixelPNG(t)) },
			check:   func() bool { return len(driver.ClipboardImage()) > 0 },
		},
		{
			name:    "files",
			replace: func() { driver.SetClipboardFiles([]string{filepath.Join(t.TempDir(), "doc.txt")}) },
			check:   func() bool { return driver.Clipboard() == "doc.txt" },
		},
	}
	for _, tc := range replacements {
		t.Run(tc.name, func(t *testing.T) {
			staleClear, err := SetSensitiveClipboardText("ephemeral-secret")
			if err != nil {
				t.Fatal(err)
			}
			tc.replace()
			if driver.ClipboardSensitive() {
				t.Fatal("replacement left ClipboardSensitive true")
			}
			cleared, err := staleClear()
			if err != nil || cleared {
				t.Fatalf("stale clear after %s: cleared=%v err=%v, want false, nil", tc.name, cleared, err)
			}
			if !tc.check() {
				t.Fatalf("stale clear mutated %s replacement", tc.name)
			}
		})
	}
}

func TestSetSensitiveClipboardTextRejectsEmptyAndNULWithoutMutatingClipboard(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if err := SetClipboardText("existing"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "bad\x00secret"} {
		if clearFn, err := SetSensitiveClipboardText(bad); err == nil || clearFn != nil {
			t.Fatalf("SetSensitiveClipboardText(%q) = (%v, %v), want nil, error", bad, clearFn != nil, err)
		}
	}
	if driver.Clipboard() != "existing" || driver.ClipboardSensitive() {
		t.Fatalf("rejected input mutated clipboard: text=%q sensitive=%v", driver.Clipboard(), driver.ClipboardSensitive())
	}
}
