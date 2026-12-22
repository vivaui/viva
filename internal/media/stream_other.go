//go:build !windows || (!amd64 && !arm64)

package media

// StreamDecoder decodes an H.264 stream into a shared GPU texture. This build
// has no stream decoder; NewH264StreamDecoder reports ErrUnsupported.
type StreamDecoder struct{}

// NewH264StreamDecoder reports ErrUnsupported on a platform without a
// streaming H.264 decoder.
func NewH264StreamDecoder(width, height int) (*StreamDecoder, error) {
	return nil, ErrUnsupported
}

// Decode reports ErrUnsupported on a platform without a streaming H.264
// decoder.
func (d *StreamDecoder) Decode(accessUnit []byte, dest Rect, mask ...Rect) (StreamPicture, bool, error) {
	return StreamPicture{}, false, ErrUnsupported
}

// ReadPixels reports ErrUnsupported on a platform without a streaming H.264
// decoder.
func (d *StreamDecoder) ReadPixels(dst []byte, rect Rect) error {
	return ErrUnsupported
}

// Close does nothing on a platform without a streaming H.264 decoder.
func (d *StreamDecoder) Close() error { return nil }
