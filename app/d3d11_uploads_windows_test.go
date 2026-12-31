package app

import (
	"runtime"
	"testing"
)

func TestPreparedWindowKeepsD3D11UploadMode(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, legacy := range []bool{true, false} {
		native, _, cleanup, err := prepareNativeWindow(Config{D3D11LegacyUploads: legacy}, nil)
		if err != nil {
			t.Fatal(err)
		}
		cleanup()
		if native.D3D11LegacyUploads != legacy {
			t.Errorf("native D3D11LegacyUploads = %t, want %t", native.D3D11LegacyUploads, legacy)
		}
	}
}
