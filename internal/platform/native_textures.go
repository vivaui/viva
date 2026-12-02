package platform

import "sync/atomic"

var (
	hostNativeTextures  atomic.Bool
	mediaNativeTextures atomic.Bool
)

// SetHostNativeTextures records whether an installed external host renderer
// supports shared GPU textures (gfx.NativeTexture).
func SetHostNativeTextures(enabled bool) {
	hostNativeTextures.Store(enabled)
}

// SetMediaNativeTextures records whether an installed external media factory
// provides shared GPU textures for ui/video.
func SetMediaNativeTextures(enabled bool) {
	mediaNativeTextures.Store(enabled)
}

// NativeTexturesEnabled reports whether the active renderer accepts shared GPU
// textures, either from the built-in platform backend or from an installed
// external host / media factory.
func NativeTexturesEnabled() bool {
	return NativeTextures || hostNativeTextures.Load() || mediaNativeTextures.Load()
}
