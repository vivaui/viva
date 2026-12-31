package windows

// SetFontThickening invalidates glyph images while preserving DirectWrite's advances,
// baselines and caret positions. The Windows engine starts with thickening off.
func (engine *textEngine) SetFontThickening(on bool) {
	if engine.thicken.Swap(on) != on {
		engine.generation.Add(1)
	}
}
