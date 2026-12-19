//go:build !ios

package darwin

import (
	"math"
	"strconv"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestNativeAccessibilitySnapshot(t *testing.T) {
	nodes := []AccessibilityNode{
		{Label: "中\x00文", Value: "a😀b", Hint: "Required", Invalid: true, Description: "field", Selection: platform.AccessibilitySelection{Valid: true, Start: 2, End: 1}, TextSelection: &gfx.TextSelection{Bounds: []gfx.Rect{{X: 1}, {Y: 2}}}},
		{Invalid: true},
		{Hint: "ok", TextSelection: &gfx.TextSelection{Bounds: []gfx.Rect{{Width: 3, Height: 4}}}},
	}
	memory := makeNativeAccessibility(nodes)
	defer freeAccessibility(memory)
	got := unsafe.Slice(memory, len(nodes))
	check := func(ptr unsafe.Pointer, length int, want string) {
		t.Helper()
		if ptr == nil || length != len(want) {
			t.Fatalf("missing pointer or wrong length %d for %q", length, want)
		}
		if value := string(unsafe.Slice((*byte)(ptr), length+1)); value != want+"\x00" {
			t.Errorf("got %q, want %q with terminator", value, want)
		}
	}
	for i, n := range got {
		check(unsafe.Pointer(n.label), int(n.label_length), nodes[i].Label)
		check(unsafe.Pointer(n.value), int(n.value_length), nodes[i].Value)
		check(unsafe.Pointer(n.description), int(n.description_length), nodes[i].Description)
		check(unsafe.Pointer(n.hint), int(n.hint_length), []string{"Required. Invalid entry", "Invalid entry", "ok"}[i])
	}
	if got[0].selection_start != 3 || got[0].selection_end != 1 || got[0].text_length != 4 {
		t.Fatal("lost reverse UTF-16 selection")
	}
	if got[0].selection_bounds_count != 2 || got[1].selection_bounds != nil || got[2].selection_bounds_count != 1 {
		t.Fatal("wrong bounds partitions")
	}
	nodes[0].TextSelection.Bounds[0].X = 99
	first := unsafe.Slice(got[0].selection_bounds, 2)
	if first[0].x != 1 || first[1].y != 2 || got[2].selection_bounds.width != 3 || got[2].selection_bounds.height != 4 {
		t.Fatal("selection bounds not copied independently")
	}
}

func TestEmptyAccessibilityUpdateReachesView(t *testing.T) {
	// The native function rejects a null view even for a zero-length update.
	if presentAccessibility(nil, []AccessibilityNode{}, platform.AccessibilityPatch{}) == nil {
		t.Fatal("empty snapshot was silently dropped")
	}
}

func TestAccessibilitySizeOverflow(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("overflow was not detected")
		}
	}()
	accessibilitySize(math.MaxInt-3, 2, 2)
}

// AppKit counts text in UTF-16 units and Viva in code points; a selection that
// crosses a character outside the basic plane must come out in AppKit's.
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

func BenchmarkNativeAccessibility(b *testing.B) {
	for _, count := range []int{40, 400, 1000, 4000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			nodes := make([]AccessibilityNode, count)
			for i := range nodes {
				nodes[i].Label = "Item " + strconv.Itoa(i)
			}
			b.ReportAllocs()
			for b.Loop() {
				freeAccessibility(makeNativeAccessibility(nodes))
			}
		})
	}
}
