//go:build viva_host || !(((windows || linux) && (amd64 || arm64)) || (darwin && cgo && (amd64 || arm64)))

package media

// defaultOpen opens a video with the system's media framework. This build of
// the package has no built-in engine: defaultOpen reports ErrUnsupported,
// which an application may answer by playing a GIF instead.
func defaultOpen(s Source) (Engine, error) {
	return nil, ErrUnsupported
}
