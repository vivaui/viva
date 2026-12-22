package windows

import "github.com/vivaui/viva/internal/platform"

// applyTransparency samples the dynamic transparency policy before a frame.
// When the request changes, the clear color follows it and every label is made
// again: an opaque target takes ClearType coverage, while a target that shows
// the desktop takes grayscale coverage.
func (state *windowState) applyTransparency() bool {
	if !state.transparency.Enabled() {
		return false
	}
	changed := state.transparency.Update()
	color := state.transparency.Clear()
	if !state.renderer.usesComposition() {
		color = state.transparency.Opaque()
	}
	if !changed && state.config.ClearColor == color {
		return false
	}
	state.config.ClearColor = color
	if state.backdropActive {
		state.renderer.color = platform.Color{}
	} else {
		state.renderer.color = color
	}
	if changed {
		for index := range state.renderer.labels {
			label := &state.renderer.labels[index]
			// Bitmaps are already premultiplied; their coverage is unchanged.
			if len(label.label.Bitmap) == 0 {
				label.scale = 0
			}
		}
		if state.transparencyChanged != nil {
			state.transparencyChanged(state.renderer.usesComposition() && state.transparency.Active())
		}
	}
	return changed
}
