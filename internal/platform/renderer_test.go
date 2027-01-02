package platform

import "testing"

func TestRendererResolve(t *testing.T) {
	for _, env := range []string{"", "0", "1"} {
		t.Setenv("VIVA_SOFTWARE_RENDERING", env)
		want := RendererAuto
		if env == "1" {
			want = RendererCPU
		}
		if RendererAuto.Resolve() != want || RendererCPU.Resolve() != RendererCPU || RendererGPU.Resolve() != RendererGPU {
			t.Fatalf("renderer override leaked across policies for %q", env)
		}
	}
}
