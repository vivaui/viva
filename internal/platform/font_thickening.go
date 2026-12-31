package platform

// ThickenCoverage boosts antialiased edges while keeping zero and full coverage
// unchanged. Grayscale surfaces store premultiplied BGRA, so all four channels
// use the same alpha-based factor. LCD masks store independent RGB coverages.
// It reports whether it processed the pixels, including the LCD alpha channel.
func ThickenCoverage(pixels []byte, lcd bool, label *TextLabel) bool {
	if len(label.Runs) > 0 || label.Color.Alpha != 1 || ColorGlyphs(label.Value) {
		return false
	}
	for len(pixels) >= 4 {
		p := pixels[:4]
		pixels = pixels[4:]
		if lcd {
			for i, v := range p[:3] {
				p[i] += byte((int(v)*(255-int(v)) + 384) / 768)
			}
			p[3] = byte((uint32(p[2])*77 + uint32(p[1])*151 + uint32(p[0])*28 + 128) >> 8)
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
	return true
}
