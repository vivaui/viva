//go:build darwin || linux || windows

package capi

import (
	"testing"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
)

func TestMarkdownWordAndLineSelectionRanges(t *testing.T) {
	text := "Hello world_123\nSecond line here"
	word := markdownWordRangeAt(text, 8) // inside "world_123"
	if got := text[word.Anchor:word.Focus]; got != "world_123" {
		t.Fatalf("wordRangeAt = %q, want %q", got, "world_123")
	}
	line := markdownLineRangeAt(text, 8)
	if got := text[line.Anchor:line.Focus]; got != "Hello world_123" {
		t.Fatalf("lineRangeAt(first) = %q, want %q", got, "Hello world_123")
	}
	line2 := markdownLineRangeAt(text, 20)
	if got := text[line2.Anchor:line2.Focus]; got != "Second line here" {
		t.Fatalf("lineRangeAt(second) = %q, want %q", got, "Second line here")
	}
}

func TestMarkdownPointerSelectionAndSafeLinks(t *testing.T) {
	var entry markdownEntry
	entry.link = -1
	entry.doc.Parse("Hello [Lithe](https://example.com/lithe) and [Bad](javascript:alert(1))\nSecond line")
	canvas := &gfx.Canvas{}
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(utf8.RuneCountInString(value)) * size / 2
	})
	canvas.SetCellMeasurer(func(size float32, face gfx.MonoFace) (float32, float32) { return size / 2, size * 1.25 })
	style := components.MarkdownStyle{Size: 13, LineHeight: 20}
	height := entry.view.Layout(canvas, style, &entry.doc, 320)
	if height <= 0 {
		t.Fatalf("expected positive markdown height, got %v", height)
	}
	entry.view.Paint(canvas, components.MarkdownPaint{
		Look:  components.MarkdownLook{},
		X:     0,
		Y:     0,
		Clip:  gfx.Rect{Width: 320, Height: height},
		Links: entry.input.Parts(),
	})
	plain := entry.view.PlainText()
	if plain == "" {
		t.Fatal("expected non-empty plain text")
	}

	// Double-click selects a word.
	res := handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		X:          6,
		Y:          8,
		ClickCount: 2,
	})
	if !res.Handled || entry.selection.Anchor == entry.selection.Focus {
		t.Fatalf("double-click did not select word: res=%+v sel=%+v", res, entry.selection)
	}
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:   gfx.PointerUp,
		Button: gfx.PointerButtonPrimary,
		X:      6,
		Y:      8,
	})

	// Triple-click selects a full line.
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		X:          6,
		Y:          8,
		ClickCount: 3,
	})
	selectedLine := entry.view.SelectedText(entry.selection)
	if selectedLine == "" || selectedLine == "Hello" {
		t.Fatalf("triple-click did not select full line: %q", selectedLine)
	}
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:   gfx.PointerUp,
		Button: gfx.PointerButtonPrimary,
		X:      6,
		Y:      8,
	})

	// Drag selection across text.
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		X:          2,
		Y:          8,
		ClickCount: 1,
	})
	moveRes := handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:   gfx.PointerMove,
		Button: gfx.PointerButtonPrimary,
		X:      80,
		Y:      8,
	})
	if !moveRes.Handled || !entry.moved {
		t.Fatalf("drag move did not register: res=%+v moved=%v", moveRes, entry.moved)
	}
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:   gfx.PointerUp,
		Button: gfx.PointerButtonPrimary,
		X:      80,
		Y:      8,
	})
	if entry.view.SelectedText(entry.selection) == "" {
		t.Fatal("drag selection produced empty text")
	}

	// Bind entry.input inside a real ui.Page so entry.input.Parts() gets a non-zero PartRange.
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Control("Markdown", &entry.input)
	}})
	page.Paint(canvas, gfx.Size{Width: 320, Height: 200})
	// Safe https link click sets pendingLink; unsafe javascript: link is ignored.
	parts := entry.input.Parts()
	safeTarget := parts.At(0)
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		Target:     safeTarget,
		X:          10,
		Y:          8,
		ClickCount: 1,
	})
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerUp,
		Button:     gfx.PointerButtonPrimary,
		Target:     safeTarget,
		X:          10,
		Y:          8,
		ClickCount: 1,
	})
	if entry.pendingLink != "https://example.com/lithe" {
		t.Fatalf("pendingLink = %q, want https://example.com/lithe", entry.pendingLink)
	}

	entry.pendingLink = ""
	unsafeTarget := parts.At(1)
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerDown,
		Button:     gfx.PointerButtonPrimary,
		Target:     unsafeTarget,
		X:          10,
		Y:          8,
		ClickCount: 1,
	})
	_ = handleMarkdownPointer(&entry, gfx.PointerEvent{
		Kind:       gfx.PointerUp,
		Button:     gfx.PointerButtonPrimary,
		Target:     unsafeTarget,
		X:          10,
		Y:          8,
		ClickCount: 1,
	})
	if entry.pendingLink != "" {
		t.Fatalf("unsafe scheme link should be ignored, got %q", entry.pendingLink)
	}
}

func TestReadMarkdownArgsValidation(t *testing.T) {
	if _, code := readMarkdownArgs(nil); code != statusInvalidArg {
		t.Fatalf("nil args = %d, want %d", code, statusInvalidArg)
	}
	var raw markdownArgsC
	raw.Size = abiSizeVivaMarkdownArgs
	if _, code := readMarkdownArgs(unsafe.Pointer(&raw)); code != statusInvalidArg {
		t.Fatalf("nil source = %d, want %d", code, statusInvalidArg)
	}
	var src strC
	raw.Source = uintptr(unsafe.Pointer(&src))
	raw.Flags = 1
	if _, code := readMarkdownArgs(unsafe.Pointer(&raw)); code != statusInvalidArg {
		t.Fatalf("nonzero flags = %d, want %d", code, statusInvalidArg)
	}
	raw.Flags = 0
	raw.FontSize = -1
	if _, code := readMarkdownArgs(unsafe.Pointer(&raw)); code != statusInvalidArg {
		t.Fatalf("negative fontSize = %d, want %d", code, statusInvalidArg)
	}
	raw.FontSize = 14
	if got, code := readMarkdownArgs(unsafe.Pointer(&raw)); code != statusOK || got.fontSize != 14 {
		t.Fatalf("valid args = (%+v, %d), want OK", got, code)
	}
	_ = ui.TextRange{}
	_ = markdown.Document{}
}
