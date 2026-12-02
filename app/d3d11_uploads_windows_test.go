package app

import (
	"runtime"
	"testing"
)

func TestPreparedWindowKeepsD3D11UploadMode(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, lowMemory := range []bool{true, false} {
		native, _, cleanup, err := prepareNativeWindow(Config{D3D11LowMemoryUploads: lowMemory}, nil)
		if err != nil {
			t.Fatal(err)
		}
		cleanup()
		if native.D3D11LowMemoryUploads != lowMemory {
			t.Errorf("native D3D11LowMemoryUploads = %t, want %t", native.D3D11LowMemoryUploads, lowMemory)
		}
	}
}
