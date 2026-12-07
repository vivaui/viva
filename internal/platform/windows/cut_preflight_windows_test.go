package windows

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/gfx"
	inputpkg "github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func TestDynamicTextInputCutPreflightRejectsReplacedPolicyWithSameText(t *testing.T) {
	selected := platform.TextState{Value: "abc", Selection: text.Range{Start: 0, End: 2}}
	state := dynamicTextState(0, 0)
	deletions, copyCalls := 0, 0
	field := testTextInput("abc", 0)
	field.Target = gfx.Item(1)
	field.State = selected
	field.CopyOverride = true
	field.CopyText = func() string {
		copyCalls++
		return "ab"
	}
	field.OnEvent = func(platform.TextEvent) (platform.TextState, error) {
		deletions++
		return selected, nil
	}
	state.textInput, state.textState, state.textEnabled = field, selected, true

	// A geometry-only update without a Cut policy leaves policy generation stable.
	geometry := state.textInput
	geometry.X++
	beforeGen := state.textPolicyGeneration
	if _, _, err := state.applyTextInputUpdate(platform.TextInputUpdate{Changed: true, Input: &geometry}); err != nil {
		t.Fatal(err)
	}
	if state.textPolicyGeneration != beforeGen {
		t.Fatalf("geometry-only update without CanCut advanced policy generation: %d -> %d", beforeGen, state.textPolicyGeneration)
	}

	// Installing CanCut and then replacing it inside the preflight callback with
	// the same target, text and selection must advance textPolicyGeneration and
	// reject the stale approval before CopyText or OnEvent runs.
	withPolicy := state.textInput
	withPolicy.CanCut = func() bool {
		replacement := state.textInput
		replacement.CanCut = func() bool { return false }
		if _, _, err := state.applyTextInputUpdate(platform.TextInputUpdate{Changed: true, Input: &replacement}); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if _, _, err := state.applyTextInputUpdate(platform.TextInputUpdate{Changed: true, Input: &withPolicy}); err != nil {
		t.Fatal(err)
	}
	revisionBefore, genBefore := state.textRevision, state.textPolicyGeneration
	if !state.textKey(uintptr('X'), 0, inputpkg.ModifierControl) {
		t.Fatal("Cut chord was not consumed")
	}
	if state.textRevision != revisionBefore {
		t.Fatalf("policy-only replacement unexpectedly advanced textRevision: %d -> %d", revisionBefore, state.textRevision)
	}
	if state.textPolicyGeneration == genBefore {
		t.Fatalf("policy-only replacement did not advance textPolicyGeneration: %d", state.textPolicyGeneration)
	}
	if copyCalls != 0 || deletions != 0 {
		t.Fatalf("stale Cut approval mutated state: copyCalls=%d deletions=%d", copyCalls, deletions)
	}
	if !state.textKey(uintptr('X'), 0, inputpkg.ModifierControl) {
		t.Fatal("follow-up Cut chord was not consumed")
	}
	if copyCalls != 0 || deletions != 0 {
		t.Fatalf("rejecting replacement policy allowed Cut: copyCalls=%d deletions=%d", copyCalls, deletions)
	}
}

func TestColumnClipboardNativeCutPreflightRejectsReplacedPolicyWithSameText(t *testing.T) {
	for _, mode := range []string{"canCut-replace", "copyText-add-reject", "copyText-replace-reject", "reject", "allow"} {
		t.Run(mode, func(t *testing.T) {
			state := columnClipboardWindow(t)
			state.config.DynamicTextInput = true
			selected := platform.TextState{Value: "abc", Selection: text.Range{Start: 0, End: 2}}
			deletions := 0
			stop := errors.New("stop after live Cut delivery")
			state.textState = selected
			state.textInput = platform.TextInput{
				Target: gfx.Item(1), Width: 120, Height: 24, FontSize: 13,
				Placed: true, CaretHeight: 1, State: selected,
				OnEvent: func(platform.TextEvent) (platform.TextState, error) {
					deletions++
					return selected, stop
				},
			}
			replaceWithReject := func() {
				next := state.textInput
				next.CanCut = func() bool { return false }
				if _, _, err := state.applyTextInputUpdateWithCancel(platform.TextInputUpdate{Changed: true, Input: &next}, func() {
					t.Fatal("non-composing Cut preflight fixture unexpectedly canceled IME")
				}); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "canCut-replace":
				state.textInput.CanCut = func() bool {
					replaceWithReject()
					return true
				}
			case "copyText-add-reject":
				state.textInput.CopyOverride = true
				state.textInput.CopyText = func() string {
					replaceWithReject()
					return "ab"
				}
			case "copyText-replace-reject":
				state.textInput.CopyOverride = true
				state.textInput.CanCut = func() bool { return true }
				state.textInput.CopyText = func() string {
					replaceWithReject()
					return "ab"
				}
			case "reject":
				state.textInput.CanCut = func() bool { return false }
			case "allow":
				state.textInput.CanCut = func() bool { return true }
			}
			if err := SetClipboardText("sentinel"); err != nil {
				t.Fatal(err)
			}
			if !state.textKey(uintptr('X'), 0, inputpkg.ModifierControl) {
				t.Fatal("Cut chord was not consumed")
			}
			wantClip, wantDeletions := "sentinel", 0
			var wantErr error
			if mode == "allow" {
				wantClip, wantDeletions, wantErr = "ab", 1, stop
			}
			if got, err := ClipboardText(); err != nil || got != wantClip || deletions != wantDeletions || state.err != wantErr {
				t.Fatalf("%s: clipboard=%q err=%v deletions=%d stateErr=%v; want %q/%d/%v", mode, got, err, deletions, state.err, wantClip, wantDeletions, wantErr)
			}
			if mode == "reject" {
				if !state.textKey(uintptr('C'), 0, inputpkg.ModifierControl) {
					t.Fatal("Copy chord was not consumed")
				}
				if got, err := ClipboardText(); err != nil || got != "ab" || deletions != 0 || state.err != nil {
					t.Fatalf("Copy while Cut rejected: clipboard=%q err=%v deletions=%d stateErr=%v", got, err, deletions, state.err)
				}
			}
		})
	}
}
