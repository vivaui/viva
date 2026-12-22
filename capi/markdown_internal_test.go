//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMarkdownPagePointerStreaming(t *testing.T) {
	inst := &Instance{mountKey: "md"}
	inst.active.Store(true)
	source := "Hello world again\n\nSecond line"
	var out markdownStateC
	var page *ui.Page
	page = ui.NewPage(ui.PageConfig{View: func() {
		s := &scope{inst: inst, page: page}
		ctx := registerScope(s)
		defer unregisterScope(s)
		inst.drawSeq++
		span := strC{Data: uintptr(unsafe.Pointer(unsafe.StringData(source))), Len: uint32(len(source))}
		args := markdownArgsC{Size: abiSizeVivaMarkdownArgs, Key: 1, FontSize: 14, LineHeight: 20, Source: uintptr(unsafe.Pointer(&span))}
		out.Size = abiSizeVivaMarkdownState
		if code := apiMarkdown(ctx, unsafe.Pointer(&args), unsafe.Pointer(&out), 0); code != statusOK {
			t.Fatalf("markdown: %d", code)
		}
		runtime.KeepAlive(span)
		runtime.KeepAlive(source)
	}})
	canvas := new(gfx.Canvas)
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(utf8.RuneCountInString(value)) * size / 2
	})
	paint := func() gfx.Hit {
		t.Helper()
		canvas.Reset()
		canvas.BeginFrame()
		page.Paint(canvas, gfx.Size{Width: 360, Height: 200})
		canvas.EndFrame()
		for _, hit := range canvas.Hits() {
			if hit.Label == "Markdown" && !hit.ID.IsZero() && hit.Cursor == gfx.PointerCursorText {
				return hit
			}
		}
		t.Fatalf("no Markdown text control: %+v", canvas.Hits())
		return gfx.Hit{}
	}
	hit := paint()
	e := inst.markdowns["n:1"]
	pointer := func(kind gfx.PointerEventKind, offset, count int, mods gfx.Modifiers) {
		t.Helper()
		caret, ok := e.state.CaretAt(offset)
		if !ok {
			t.Fatalf("no caret at %d in %q", offset, e.state.PlainText())
		}
		res := page.Pointer(gfx.PointerEvent{Target: hit.ID, Kind: kind, Button: gfx.PointerButtonPrimary,
			X: caret.X, Y: caret.Y + caret.Height/2, ClickCount: count, Captured: kind != gfx.PointerDown, Modifiers: mods})
		if !res.Handled || kind == gfx.PointerDown && res.Focus != hit.ID {
			t.Fatalf("pointer %v on %v: %+v", kind, hit.ID, res)
		}
	}
	want := func(text string) {
		t.Helper()
		if got := e.state.SelectedText(); got != text {
			t.Fatalf("selected %q, want %q (plain %q)", got, text, e.state.PlainText())
		}
	}
	pointer(gfx.PointerDown, 1, 1, 0)
	pointer(gfx.PointerMove, 4, 1, 0)
	pointer(gfx.PointerUp, 4, 1, 0)
	want("ell")
	pointer(gfx.PointerDown, 2, 2, 0)
	want("Hello")
	pointer(gfx.PointerMove, 8, 2, 0)
	want("Hello world")
	source += " is streaming"
	hit = paint()
	if !e.selection.Dragging() || out.Flags != markdownFlagHasSelection {
		t.Fatalf("lost live selection: %+v, flags %x", e.selection, out.Flags)
	}
	want("Hello world")
	pointer(gfx.PointerUp, 8, 2, 0)
	pointer(gfx.PointerDown, 14, 1, gfx.ModifierShift)
	pointer(gfx.PointerUp, 14, 1, gfx.ModifierShift)
	want("Hello world again")
	pointer(gfx.PointerDown, 2, 3, 0)
	pointer(gfx.PointerUp, 2, 3, 0)
	if got := strings.TrimSpace(e.state.SelectedText()); got != "Hello world again" {
		t.Fatalf("triple click: %q", got)
	}
	source = "**Hi**"
	hit = paint()
	want("Hi")
	if e.selection.Focus.Offset != 2 || out.Flags != markdownFlagHasSelection {
		t.Fatalf("selection not clamped to rendered bytes: %+v, flags %x", e.selection, out.Flags)
	}
	source = "Hello world again"
	hit = paint()
	want("He")
	pointer(gfx.PointerDown, 7, 2, 0)
	pointer(gfx.PointerUp, 7, 2, 0)
	source = "Hello"
	paint()
	want("")
	if out.Flags != 0 {
		t.Fatalf("collapsed selection flags %x", out.Flags)
	}
}

func TestMarkdownSourceOwnershipAndLimits(t *testing.T) {
	buf := []byte(strings.Repeat("a", maxMarkdownSourceBytes))
	span := struct {
		data             *byte
		length, reserved uint32
	}{&buf[0], uint32(len(buf)), 0}
	ptr := unsafe.Pointer(&span)
	s := new(scope)
	text, code := readMarkdownSource(ptr, s, "")
	if code != statusOK || len(text) != len(buf) {
		t.Fatalf("maximum source: %d bytes, code %d", len(text), code)
	}
	if n := testing.AllocsPerRun(20, func() {
		s.textBytes = 0
		got, code := readMarkdownSource(ptr, s, text)
		if code != statusOK || unsafe.StringData(got) != unsafe.StringData(text) || s.textBytes != len(buf) {
			t.Fatal("unchanged source not reused or not charged")
		}
	}); n != 0 {
		t.Fatalf("warm read allocated %v times", n)
	}
	s.textBytes = maxFrameTextBytes
	if _, code := readMarkdownSource(ptr, s, text); code != statusLimit {
		t.Fatalf("frame limit: %d", code)
	}
	s.textBytes = 0
	buf[0] = 0xff
	if _, code := readMarkdownSource(ptr, s, text); code != statusInvalidArg || text[0] != 'a' {
		t.Fatal("borrow retained or invalid UTF-8 accepted")
	}
	span.length++
	if _, code := readMarkdownSource(ptr, s, text); code != statusLimit {
		t.Fatalf("source limit: %d", code)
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
}
