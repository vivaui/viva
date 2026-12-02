// Package media exposes Viva's native video engine contract for external hosts.
//
// An external host registers a Factory with UseFactory so ui/video.Open,
// ui/video.OpenURL and ui/video.OpenData decode frames into shared GPU
// textures (gfx.NativeTexture) that the host's renderer draws. Installing a
// non-nil Factory also enables shared native textures in the frame builder.
//
// Ordinary applications that do not import ui/video or host/media link none of
// it.
package media

import internalmedia "github.com/vivaui/viva/internal/media"

type (
	Source  = internalmedia.Source
	Picture = internalmedia.Picture
	State   = internalmedia.State
	Engine  = internalmedia.Engine
	Factory = internalmedia.Factory
)

const (
	Loading   = internalmedia.Loading
	Ready     = internalmedia.Ready
	Buffering = internalmedia.Buffering
	Ended     = internalmedia.Ended
	Failed    = internalmedia.Failed
)

// ErrUnsupported reports that no native media framework can play video.
var ErrUnsupported = internalmedia.ErrUnsupported

// UseFactory installs an external host's video engine factory for future
// ui/video Open calls. Passing nil restores built-in media behavior. The
// returned release function is idempotent and cannot remove a newer
// registration.
func UseFactory(factory Factory) func() {
	return internalmedia.UseFactory(factory)
}
