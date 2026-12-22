//go:build js && wasm

package app

import (
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/platform/web"
)

// webTextInput adapts the application's TextInputProvider to the browser's.
// The input it hands the runtime is reused, so resolving the focused field on a
// repaint allocates nothing beyond the editor's own snapshot.
func webTextInput(provider TextInputProvider) web.TextInputProvider {
	if provider == nil {
		return nil
	}
	var active *TextInput
	var revision uint64
	var native platform.TextInput
	native = platform.TextInput{
		CopyText: func() string {
			owner := active
			if owner == nil || owner.CopyText == nil {
				return ""
			}
			before, epoch, editor := native.State, revision, owner.Editor
			value := owner.CopyText()
			if active != owner || revision != epoch || native.State != before || owner.Editor != editor {
				return ""
			}
			return value
		},
		CanCut: func() bool {
			owner := active
			if owner == nil {
				return false
			}
			if owner.CanCut == nil {
				return true
			}
			before, epoch, editor := native.State, revision, owner.Editor
			ownerState := platformTextState(owner.State)
			if editor != nil {
				ownerState = platform.EditorState(editor)
			}
			allowed := owner.CanCut()
			if !allowed || active != owner || revision != epoch || native.State != before || owner.Editor != editor {
				return false
			}
			if editor != nil {
				return platform.EditorState(editor) == ownerState
			}
			return platformTextState(owner.State) == ownerState
		},
		OnEvent: func(event platform.TextEvent) (platform.TextState, error) {
			if active == nil {
				return platform.TextState{}, nil
			}
			if active.Editor != nil {
				event.Apply(active.Editor)
				return platform.EditorState(active.Editor), nil
			}
			if active.OnEvent == nil {
				return platformTextState(active.State), nil
			}
			state, err := active.OnEvent(appTextEvent(event))
			return platformTextState(state), err
		},
	}
	return func(context web.TextInputContext) *platform.TextInput {
		revision++
		active = provider(TextInputContext{
			ID: context.ID, Bounds: context.Bounds, Multiline: context.Multiline,
			Layer: context.Layer, ReadOnly: context.ReadOnly, Secure: context.Secure,
			NavigationKeys: context.NavigationKeys, EnterRouting: context.EnterRouting, Terminal: context.Terminal, TypeAhead: context.TypeAhead,
			TextBounds: context.TextBounds, FontSize: context.FontSize, FontWeight: context.FontWeight, Face: context.Face,
			TextColor: context.TextColor, Alignment: context.Alignment, HideNativeOverlays: context.HideNativeOverlays,
		})
		if active == nil {
			return nil
		}
		native.Target, native.Multiline = context.ID, context.Multiline
		native.Layer = context.Layer
		native.Secure = context.Secure
		native.Terminal = context.Terminal || context.TypeAhead
		native.FontSize, native.Weight = active.FontSize, active.Weight
		native.Face = active.Face
		if native.Face == 0 {
			native.Face = context.Face
		}
		native.MonoFace = active.MonoFace
		native.AltSendsEscape = active.AltSendsEscape
		native.KeyReleases = active.KeyReleases && context.Terminal
		native.NavigationKeys = active.NavigationKeys || context.NavigationKeys
		native.EnterRouting = active.EnterRouting || context.EnterRouting
		native.CopyOverride = active.CopyOverride
		native.HideNativeOverlays = active.HideNativeOverlays || context.HideNativeOverlays
		native.X, native.Y = active.Bounds.X, active.Bounds.Y
		native.Width, native.Height = active.Bounds.Width, active.Bounds.Height
		native.Color = platform.Color{
			Red: float64(active.Color.Red), Green: float64(active.Color.Green),
			Blue: float64(active.Color.Blue), Alpha: float64(active.Color.Alpha),
		}
		if active.Editor != nil {
			native.State = platform.EditorState(active.Editor)
		} else {
			native.State = platformTextState(active.State)
		}
		alignment := active.Alignment
		if alignment == 0 {
			alignment = context.Alignment
		}
		native.Alignment = resolveTextInputAlignment(alignment, native.State.Value, native.State.Selection.End)
		return &native
	}
}
