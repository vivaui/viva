//go:build !android

package linux

// 仅更新字形位图，保留 Pango 的字宽、基线和光标位置。
func (engine *textEngine) SetFontThickening(on bool) {
	if engine.thicken.Swap(on) != on {
		engine.generation.Add(1)
	}
}

// 增加抗锯齿边缘的覆盖率，保留全透明和全覆盖像素。
// 灰度表面为预乘 BGRA，LCD 表面为独立的三通道掩码。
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
