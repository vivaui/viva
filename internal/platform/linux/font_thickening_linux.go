//go:build !android

package linux

// SetFontThickening invalidates glyph images while preserving Pango's advances,
// baselines and caret positions. The Linux engine starts with thickening off.
func (engine *textEngine) SetFontThickening(on bool) {
	if engine.thicken.Swap(on) != on {
		engine.generation.Add(1)
	}
}
