//go:build linux && vivagtk

package linux

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func TestGTKNativeDisabledIME(t *testing.T) {
	testGTKNativeTentativeProbe(t, 1, func(p *gtkTentativeProbe) {
		p.install(text.NewEditor(""))
		if err := p.compose(); err != nil {
			p.record("disable and restore native input", err.Error())
			return
		}
		old := p.w.ime.ctx
		p.w.g.objectRef(old)
		defer p.w.g.objectUnref(old)
		var keys []platform.KeyEvent
		rawText := 0
		p.w.config.OnKey = func(key platform.KeyEvent) (platform.Frame, error) {
			keys = append(keys, key)
			return platform.Frame{}, nil
		}
		field := p.w.text.input
		field.Terminal, field.KeyReleases, field.DisableIME = true, true, true
		field.State = platform.TextState{}
		field.OnEvent = func(platform.TextEvent) (platform.TextState, error) { rawText++; return platform.TextState{}, nil }
		p.w.present(platform.Frame{TextInput: platform.TextInputUpdate{Changed: true, Input: &field}}, nil)
		if p.w.ime.filtering() || p.w.ime.ctx != 0 || rawText != 0 {
			t.Error("raw input retained its native context or accepted its closing text")
		}
		p.w.ime.commit("stale")
		p.keyIngress = true
		for _, symbol := range []uint32{'n', 0xffe1} {
			if err := p.press(0, symbol, 0); err != nil {
				t.Error(err)
			}
			if err := p.release(symbol, 0); err != nil {
				t.Error(err)
			}
		}
		if len(keys) != 4 || keys[0].Typed != "n" || !keys[1].Release || !keys[3].Release || rawText != 0 {
			t.Errorf("raw key ingress: keys=%+v text=%d", keys, rawText)
		}
		p.keyIngress = false
		p.install(text.NewEditor(""))
		if !p.w.ime.filtering() || p.w.ime.ctx == old {
			t.Error("ordinary input did not reopen a fresh native context")
		}
		if err := p.compose(); err != nil {
			t.Error(err)
		}
		if err := p.press(p.w.ime.ctx, ' ', (1<<2)|(1<<0)); err != nil {
			t.Error(err)
		}
		if p.editor.String() != "Ω" {
			t.Errorf("restored composition=%q", p.editor.String())
		}
		p.record("disable and restore native input")
	})
}
