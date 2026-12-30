package ui_test

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type fakeAsyncClipboard struct {
	syncCalls int
	writeVal  string
	writeDone func(error)
	readDone  func(string, error)
}

func (c *fakeAsyncClipboard) ClipboardText() (string, error) {
	c.syncCalls++
	return "", errors.New("sync unsupported")
}

func (c *fakeAsyncClipboard) SetClipboardText(string) error {
	c.syncCalls++
	return errors.New("sync unsupported")
}

func (c *fakeAsyncClipboard) SetPrimarySelection(string) error { return nil }

func (c *fakeAsyncClipboard) ClipboardTextAsync(done func(string, error)) error {
	c.readDone = done
	return nil
}

func (c *fakeAsyncClipboard) SetClipboardTextAsync(value string, done func(error)) error {
	c.writeVal, c.writeDone = value, done
	return nil
}

type countingInvalidator struct {
	count int
}

func (i *countingInvalidator) Invalidate() { i.count++ }

func TestTextFieldEditMenuAsyncClipboardAndABA(t *testing.T) {
	var field ui.Field
	editor := text.NewEditor("hello world")
	field.Bind(editor)
	clip := &fakeAsyncClipboard{}
	inv := &countingInvalidator{}

	p := ui.NewPage(ui.PageConfig{
		CanvasMenus: true,
		Invalidator: inv,
		View: func() {
			ui.Column().Pad(16).Children(func() {
				ui.TextField(&field, "Name", "")
			})
		},
	})
	defer p.Close()
	host := ui.Host{Clipboard: clip}
	p.Attach(&host)
	driver, err := app.NewDriver(app.Config{
		Width: 400, Height: 200,
		Tree: host.Tree, Paint: host.Paint, TextInput: host.TextInput,
		OnScroll: host.OnScroll, OnKey: host.OnKey, OnShortcut: host.OnShortcut,
		OnPointer: host.OnPointer,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &pageDriver{t: t, driver: driver}

	// Async Copy uses SetClipboardTextAsync without calling sync API.
	editor.SetSelection(text.Range{Start: 0, End: 5})
	d.secondaryClick("Name")
	d.click("Copy")
	if clip.syncCalls != 0 || clip.writeVal != "hello" || clip.writeDone == nil {
		t.Fatalf("async copy: syncCalls=%d writeVal=%q hasDone=%v", clip.syncCalls, clip.writeVal, clip.writeDone != nil)
	}
	clip.writeDone(nil)

	// Async Cut waits for write completion, discards on error, and deletes on success.
	clip.writeVal, clip.writeDone = "", nil
	d.secondaryClick("Name")
	d.click("Cut")
	if clip.writeVal != "hello" || editor.String() != "hello world" || clip.writeDone == nil {
		t.Fatalf("cut before ack: writeVal=%q text=%q", clip.writeVal, editor.String())
	}
	clip.writeDone(errors.New("denied"))
	if editor.String() != "hello world" {
		t.Fatalf("denied cut mutated text to %q", editor.String())
	}

	// Async Cut discards stale completion after ABA (edit + undo + restore selection).
	clip.writeVal, clip.writeDone = "", nil
	d.secondaryClick("Name")
	d.click("Cut")
	editor.Insert("X")
	if !editor.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	editor.SetSelection(text.Range{Start: 0, End: 5})
	clip.writeDone(nil)
	if editor.String() != "hello world" {
		t.Fatalf("stale async cut after ABA deleted text: %q", editor.String())
	}

	// Async Cut deletes on fresh success and invalidates the page.
	beforeInv := inv.count
	clip.writeVal, clip.writeDone = "", nil
	d.secondaryClick("Name")
	d.click("Cut")
	clip.writeDone(nil)
	if editor.String() != " world" {
		t.Fatalf("text after async cut = %q, want %q", editor.String(), " world")
	}
	if inv.count <= beforeInv {
		t.Fatalf("expected async cut to invalidate page (%d -> %d)", beforeInv, inv.count)
	}

	// Async Paste folds newlines on single-line TextField.
	editor.SetSelection(text.Range{Start: 0, End: 0})
	clip.readDone = nil
	d.secondaryClick("Name")
	d.click("Paste")
	if clip.readDone == nil {
		t.Fatal("async paste did not start ClipboardTextAsync")
	}
	beforeInv = inv.count
	clip.readDone("a\nb", nil)
	if editor.String() != "a b world" {
		t.Fatalf("text after async paste = %q, want %q", editor.String(), "a b world")
	}
	if inv.count <= beforeInv {
		t.Fatalf("expected async paste to invalidate page (%d -> %d)", beforeInv, inv.count)
	}

	// Async Paste discards stale completion after ABA (edit + undo + restore selection).
	editor.SetSelection(text.Range{Start: 0, End: 3})
	clip.readDone = nil
	d.secondaryClick("Name")
	d.click("Paste")
	editor.Insert("Z")
	if !editor.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	editor.SetSelection(text.Range{Start: 0, End: 3})
	clip.readDone("WRONG", nil)
	if editor.String() != "a b world" {
		t.Fatalf("stale async paste after ABA mutated text: %q", editor.String())
	}

	// Async Paste discards completion after the page closes.
	clip.readDone = nil
	d.secondaryClick("Name")
	d.click("Paste")
	p.Close()
	clip.readDone("AFTER CLOSE", nil)
	if editor.String() != "a b world" {
		t.Fatalf("async paste after Close mutated text: %q", editor.String())
	}
}
