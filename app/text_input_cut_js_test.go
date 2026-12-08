//go:build !viva_host && js && wasm

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform/web"
	"github.com/vivaui/viva/text"
)

func TestWebCutPreflightRejectsReentrantEditorHandoff(t *testing.T) {
	first := &TextInput{Editor: text.NewEditor("abc")}
	second := &TextInput{Editor: text.NewEditor("abc"), CanCut: func() bool { return false }}
	first.Editor.SetSelection(text.Range{Start: 0, End: 2})
	second.Editor.SetSelection(text.Range{Start: 0, End: 2})
	current := first
	var resolve web.TextInputProvider
	first.CanCut = func() bool {
		current = second
		resolve(web.TextInputContext{ID: gfx.Item(1)})
		return true
	}
	resolve = webTextInput(func(TextInputContext) *TextInput { return current })
	input := resolve(web.TextInputContext{ID: gfx.Item(1)})
	if input.CanCut() {
		t.Fatal("an old editor allowed Cut after a same-text replacement vetoed it")
	}
}

func TestWebCopyTextRejectsReentrantEditorHandoff(t *testing.T) {
	first := &TextInput{Editor: text.NewEditor("abc")}
	second := &TextInput{Editor: text.NewEditor("abc")}
	current := first
	var resolve web.TextInputProvider
	first.CopyText = func() string {
		current = second
		resolve(web.TextInputContext{ID: gfx.Item(1)})
		return "ab"
	}
	resolve = webTextInput(func(TextInputContext) *TextInput { return current })
	input := resolve(web.TextInputContext{ID: gfx.Item(1)})
	if value := input.CopyText(); value != "" {
		t.Fatalf("old owner copied %q after replacement", value)
	}
}
