//go:build darwin && !ios

package darwin

import "testing"

func TestPasteboardSensitiveTextMarksConcealedAndClearsOnlyAtSameChangeCount(t *testing.T) {
	name := privateName(t)
	clearFn, err := putPrivatePasteboardSensitiveText(name, "s3cret-pass-中")
	if err != nil {
		t.Fatal(err)
	}
	if text, err := privatePasteboardText(name); err != nil || text != "s3cret-pass-中" {
		t.Fatalf("pasteboard text = %q, %v, want secret", text, err)
	}
	for _, uti := range []string{"org.nspasteboard.ConcealedType", "org.nspasteboard.TransientType"} {
		if !privatePasteboardHasType(name, uti) {
			t.Fatalf("pasteboard missing concealment type %q", uti)
		}
	}

	// Untouched pasteboard: clear empties it and reports true.
	cleared, err := clearFn()
	if err != nil || !cleared {
		t.Fatalf("clear unchanged: cleared=%v err=%v, want true, nil", cleared, err)
	}
	if text, err := privatePasteboardText(name); err != nil || text != "" {
		t.Fatalf("after clear: text=%q err=%v, want empty", text, err)
	}

	// Replaced pasteboard: clear leaves the replacement untouched and reports false.
	clearFn2, err := putPrivatePasteboardSensitiveText(name, "second-secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := putPrivatePasteboardHTML(name, "<b>keep</b>", "keep"); err != nil {
		t.Fatal(err)
	}
	if privatePasteboardHasType(name, "org.nspasteboard.ConcealedType") {
		t.Fatal("replacement copy retained org.nspasteboard.ConcealedType")
	}
	cleared, err = clearFn2()
	if err != nil || cleared {
		t.Fatalf("clear after replacement: cleared=%v err=%v, want false, nil", cleared, err)
	}
	if text, err := privatePasteboardText(name); err != nil || text != "keep" {
		t.Fatalf("pasteboard after skipped clear = %q, %v, want keep", text, err)
	}
}
