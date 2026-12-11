//go:build !ios

package darwin

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

// AppKit counts text in UTF-16 units and Viva in code points; a selection that
// crosses a character outside the basic plane must come out in AppKit's.
func TestAccessibilityHintCarriesInvalid(t *testing.T) {
	if got := darwinAccessibilityHint(platform.AccessibilityNode{Hint: "Required"}); got != "Required" {
		t.Fatalf("valid hint = %q", got)
	}
	if got := darwinAccessibilityHint(platform.AccessibilityNode{Invalid: true}); got != "Invalid entry" {
		t.Fatalf("invalid hint = %q", got)
	}
	if got := darwinAccessibilityHint(platform.AccessibilityNode{Hint: "Required", Invalid: true}); got != "Required. Invalid entry" {
		t.Fatalf("invalid hint over an existing hint = %q", got)
	}
}

func TestNativeSelectionCountsInUTF16(t *testing.T) {
	node := platform.AccessibilityNode{
		Value:     "before a\U0001F468b after",
		Selection: platform.AccessibilitySelection{Start: 8, End: 10, Valid: true},
	}
	start, end, length := nativeSelection(node)
	if start != 8 || end != 11 || length != 17 {
		t.Fatalf("selection = %d..%d of %d, want 8..11 of 17", start, end, length)
	}
	if _, _, length := nativeSelection(platform.AccessibilityNode{Value: "x"}); length != 0 {
		t.Fatal("a node with no caret reported a text length")
	}
}
