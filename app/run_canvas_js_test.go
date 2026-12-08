//go:build !viva_host && js && wasm

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/web"
	"github.com/vivaui/viva/text"
)

func captureWeb(t *testing.T) *web.Config {
	t.Helper()
	var got web.Config
	previous := runWeb
	runWeb = func(config web.Config) error { got = config; return nil }
	t.Cleanup(func() { runWeb = previous })
	return &got
}

func TestRunCanvasHandsTheApplicationToThePage(t *testing.T) {
	var tree gfx.Tree
	var invalidator Invalidator
	canvas := &gfx.Canvas{}
	wakeCount, requests := 0, 0
	updated := false
	forwarded := [2]float32{}
	previous := runWeb
	t.Cleanup(func() { runWeb = previous })
	runWeb = func(got web.Config) error {
		if got.Title != "Notes" || got.Width <= 0 || got.Height <= 0 {
			t.Errorf("page got title %q and size %dx%d, want the title and the default size", got.Title, got.Width, got.Height)
		}
		if got.Canvas != canvas {
			t.Error("the page must paint into the caller's canvas")
		}
		if got.Paint == nil || got.TextInput == nil {
			t.Error("Paint and TextInput must reach the page")
		}
		if got.ForwardWheel == nil || got.Waker == nil || got.OnWake == nil || got.OnClosed == nil {
			t.Fatal("wheel, wake and close handlers must reach the page")
		}
		got.ForwardWheel(1.5, -2.5)
		if forwarded != [2]float32{1.5, -2.5} {
			t.Errorf("the page forwarded %v, want the application's callback", forwarded)
		}
		got.Waker.Bind(func() { requests++ })
		defer got.Waker.Unbind()
		if !invalidator.Post(func() { updated = true }) || requests != 1 || updated {
			t.Fatal("Post must schedule a page wake without running the update inline")
		}
		got.OnWake()
		got.OnClosed()
		if invalidator.Post(func() { t.Error("late update ran") }) {
			t.Error("a closed page must refuse posts")
		}
		got.OnWake()
		return nil
	}
	err := RunCanvas(Config{
		Title: "Notes", Tree: &tree, Invalidator: &invalidator,
		OnWake: func() {
			wakeCount++
			if !updated {
				t.Error("the page must apply the posted update before OnWake")
			}
		},
		Paint:        func(*gfx.Canvas, gfx.Size) {},
		TextInput:    func(TextInputContext) *TextInput { return nil },
		ForwardWheel: func(deltaX, deltaY float32) { forwarded = [2]float32{deltaX, deltaY} },
	}, canvas)
	if err != nil {
		t.Fatal(err)
	}
	if wakeCount != 1 || requests != 1 {
		t.Errorf("got %d requested wakes and %d callbacks, want one each before close", requests, wakeCount)
	}
}

func TestRunCanvasRejectsWhatNativeRejects(t *testing.T) {
	got := captureWeb(t)
	if err := RunCanvas(Config{Width: -1, Height: 10}, nil); err == nil {
		t.Error("a negative window size must be an error, as on every platform")
	}
	if got.Paint != nil {
		t.Error("the page must not start for an invalid configuration")
	}
}

func TestRunStartsThePageAsTheWindow(t *testing.T) {
	got := captureWeb(t)
	if err := Run(Config{Title: "Static"}); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Static" || got.Paint != nil {
		t.Fatalf("Run must mount a page with the config and no paint callback, got %q %v", got.Title, got.Paint != nil)
	}
}

func TestWebTextInputConnectsAnEditorToTheBrowser(t *testing.T) {
	editor := text.NewEditor("hello")
	provider := webTextInput(func(context TextInputContext) *TextInput {
		if context.ID != gfx.Item(7) {
			return nil
		}
		return &TextInput{Editor: editor}
	})
	if provider(web.TextInputContext{ID: gfx.Item(8)}) != nil {
		t.Fatal("a field the application does not edit must not become a browser editor")
	}
	input := provider(web.TextInputContext{ID: gfx.Item(7), Bounds: gfx.Rect{X: 5, Y: 6, Width: 100, Height: 20}, FontSize: 14})
	if input == nil || input.State.Value != "hello" || input.Target != gfx.Item(7) {
		t.Fatalf("the browser must start from the editor's text, got %+v", input)
	}
	state, err := input.OnEvent(platform.TextEvent{Kind: platform.TextInsert, Text: " there"})
	if err != nil {
		t.Fatal(err)
	}
	if editor.String() != "hello there" || state.Value != "hello there" {
		t.Errorf("an edit from the browser must reach the editor: editor %q, state %q", editor.String(), state.Value)
	}
}

func TestWebTextInputPreservesTaggedCompositionAndOwnership(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "editor"
		if custom {
			name = "handler"
		}
		t.Run(name, func(t *testing.T) {
			editor := text.NewEditor("abcd")
			if !editor.EnableTentativeComposition() {
				t.Fatal("capability setup refused")
			}
			editor.SetSelection(text.Range{Start: 1, End: 2})
			var received TextEvent
			provider := webTextInput(func(TextInputContext) *TextInput {
				if custom {
					return &TextInput{State: TextStateOf(editor), OnEvent: func(event TextEvent) (TextState, error) {
						received = event
						event.Apply(editor)
						return TextStateOf(editor), nil
					}}
				}
				return &TextInput{Editor: editor}
			})
			input := provider(web.TextInputContext{ID: gfx.Item(7), Multiline: true})
			if !input.State.TentativeComposition || input.State.CompositionIdentity != editor.TentativeCompositionIdentity() {
				t.Fatal("Web state dropped capability ownership")
			}
			for _, event := range []platform.TextEvent{
				{Kind: platform.TextSetMarked, CompositionPhase: text.CompositionUpdate, Text: "\u00e9\U0001d11e", MarkedSelection: text.Range{Start: 2, End: 2}},
				{Kind: platform.TextInsert, CompositionPhase: text.CompositionResult, Text: "r", HasReplacementUTF16: true, ReplacementUTF16: text.UTF16Range{Start: 5, Length: 1}},
			} {
				state, err := input.OnEvent(event)
				if err != nil || state != platform.EditorState(editor) {
					t.Fatalf("Web acknowledgment = %+v, err=%v", state, err)
				}
				if custom && received != appTextEvent(event) {
					t.Fatalf("Web handler lost tagged fields: %+v", received)
				}
			}
			if editor.String() != "acdr" || editor.CompositionActive() {
				t.Fatalf("Web tagged result = %+v", TextStateOf(editor))
			}
		})
	}
}

func TestWebTextInputPreservesAlignment(t *testing.T) {
	for _, testcase := range []struct {
		name      string
		value     string
		alignment gfx.Alignment
		want      gfx.Alignment
	}{
		{"right", "hello", gfx.AlignRight, gfx.AlignRight},
		{"start RTL", "שלום", gfx.AlignStart, gfx.AlignRight},
		{"end RTL", "שלום", gfx.AlignEnd, gfx.AlignLeft},
		{"end LTR", "hello", gfx.AlignEnd, gfx.AlignRight},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			provider := webTextInput(func(TextInputContext) *TextInput {
				return &TextInput{Editor: text.NewEditor(testcase.value), Alignment: testcase.alignment}
			})
			input := provider(web.TextInputContext{ID: gfx.Item(7), Bounds: gfx.Rect{Width: 200, Height: 30}})
			if input == nil || input.Alignment != testcase.want {
				t.Fatalf("browser alignment = %+v, want %v", input, testcase.want)
			}
		})
	}
}

func TestWebTextInputPreservesPaintedEditorOverlays(t *testing.T) {
	editor := text.NewEditor("source")
	provider := webTextInput(func(context TextInputContext) *TextInput {
		if !context.HideNativeOverlays {
			t.Fatal("the painted editor must declare that it owns the caret and selection")
		}
		return &TextInput{Editor: editor}
	})
	input := provider(web.TextInputContext{ID: gfx.Item(1), HideNativeOverlays: true})
	if input == nil || !input.HideNativeOverlays {
		t.Fatal("browser text input must not draw a second caret or selection over the canvas")
	}
}

func TestWebTextInputPassesEventsToAHandlerThatOwnsThem(t *testing.T) {
	var seen TextEvent
	provider := webTextInput(func(TextInputContext) *TextInput {
		return &TextInput{
			State: TextState{Value: "abc"},
			OnEvent: func(event TextEvent) (TextState, error) {
				seen = event
				return TextState{Value: "abcX"}, nil
			},
		}
	})
	input := provider(web.TextInputContext{ID: gfx.Item(1)})
	state, err := input.OnEvent(platform.TextEvent{Kind: platform.TextInsert, Text: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if seen.Kind != TextInsert || seen.Text != "X" || state.Value != "abcX" {
		t.Errorf("handler saw %+v and answered %q", seen, state.Value)
	}
}

func TestWebTextInputCarriesCopyOverride(t *testing.T) {
	provider := webTextInput(func(TextInputContext) *TextInput {
		return &TextInput{CopyOverride: true, CopyText: func() string { return "first\nsecond" }}
	})
	input := provider(web.TextInputContext{ID: gfx.Item(1), Secure: true})
	if !input.CopyOverride || input.CopyText == nil || input.CopyText() != "first\nsecond" || !input.Secure {
		t.Fatalf("browser copy override = %v", input.CopyOverride)
	}
	terminal := provider(web.TextInputContext{ID: gfx.Item(2), Terminal: true})
	if !terminal.Terminal || !terminal.CopyOverride || terminal.CopyText() != "first\nsecond" {
		t.Fatalf("terminal copy override = %+v", terminal)
	}
}

func TestWebTextInputKeepsTerminalKeyboardSemantics(t *testing.T) {
	provider := webTextInput(func(TextInputContext) *TextInput {
		return &TextInput{KeyReleases: true, AltSendsEscape: true}
	})
	input := provider(web.TextInputContext{ID: gfx.Item(1), Terminal: true})
	if input == nil || !input.Terminal || !input.KeyReleases || !input.AltSendsEscape {
		t.Fatalf("terminal input = %+v, want Terminal and KeyReleases and AltSendsEscape", input)
	}
	typeAhead := provider(web.TextInputContext{ID: gfx.Item(2), TypeAhead: true})
	if typeAhead == nil || !typeAhead.Terminal || typeAhead.KeyReleases {
		t.Fatalf("type-ahead input = %+v, want Terminal without releases", typeAhead)
	}
}
