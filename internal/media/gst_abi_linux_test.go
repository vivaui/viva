//go:build !viva_host && linux && (amd64 || arm64) && gstabi

package media

import "testing"

func TestGStreamerABIFromInstalledHeaders(t *testing.T) {
	for _, mismatch := range gstABILayoutMismatches() {
		t.Error(mismatch)
	}
}
