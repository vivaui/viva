//go:build !android

package linux

// SetFontThickening invalidates glyph images while preserving Pango's advances,
// baselines and caret positions. The Linux engine starts with thickening off.
func (engine *textEngine) SetFontThickening(on bool) {
	if engine.thicken.Swap(on) != on {
		engine.generation.Add(1)
	}
}

// thickenCoverage boosts antialiased edges while keeping zero and full coverage
// unchanged. Grayscale surfaces store premultiplied BGRA, so all four channels
// use the same alpha-based factor. LCD masks store independent RGB coverages.
func thickenCoverage(pixels []byte, lcd bool) {
	for len(pixels) >= 4 {
		p := pixels[:4]
		pixels = pixels[4:]
		if lcd {
			for i, v := range p[:3] {
				p[i] += byte((int(v)*(255-int(v)) + 384) / 768)
			}
			continue
		}
		if p[3] == 0 || p[3] == 255 {
			continue
		}
		gap := 255 - int(p[3])
		for i, v := range p {
			p[i] += byte((int(v)*gap + 640) / 1280)
		}
	}
}
