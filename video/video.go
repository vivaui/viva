// Package video decodes an H.264 stream on the GPU into a shared texture.
// The decoder keeps a surface of width by height pixels, rotating between two
// shared textures, and draws each decoded picture into it, so an application
// whose stream updates a surface can show the picture where it was decoded,
// without reading it back through memory.
//
// A stream is Annex B H.264 access units, one per Decode call. The surface
// texture is shared with the window's renderer through gfx.NativeTexture and
// Canvas.DrawTexture. The platform decoder is Media Foundation with Direct3D
// 11 on Windows; elsewhere NewH264Decoder reports ErrUnsupported and the
// application keeps its own decoding path.
package video

import (
	"errors"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/media"
)

// ErrUnsupported reports a platform without a GPU H.264 stream decoder.
var ErrUnsupported = media.ErrUnsupported

// Rect is a rectangle of pixels in a surface.
type Rect struct{ X, Y, Width, Height int }

// Frame is a picture drawn into the decoder's shared surface texture. Updated
// is the part of the surface the picture drew into, in surface pixels.
type Frame struct {
	Texture gfx.NativeTexture
	Updated Rect
}

// Decoder decodes an H.264 Annex B stream into a shared surface of width by
// height pixels. The surface holds its pixels from picture to picture.
type Decoder struct {
	decoder *media.StreamDecoder
	version uint32
	closed  bool
}

// NewH264Decoder makes a decoder whose surface is width by height pixels. It
// returns ErrUnsupported when the platform cannot decode H.264 into a shared
// texture. Close releases the decoder and its texture.
func NewH264Decoder(width, height int) (*Decoder, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("video: the decoder's surface must have a positive size")
	}
	decoder, err := media.NewH264StreamDecoder(width, height)
	if err != nil {
		return nil, err
	}
	return &Decoder{decoder: decoder}, nil
}

// Decode feeds one H.264 access unit. dest is the rectangle of the surface
// the access unit names. If the decoded picture reaches dest's far edge it
// is aligned with the surface and the picture is drawn at (0, 0), clipped to
// dest and the surface; otherwise the picture is local to dest and is drawn
// at (dest.X, dest.Y), clipped to dest and the surface. The picture is drawn
// one pixel to one surface pixel, keeping the rest of the surface, and the
// frame names the surface texture and the rectangle it drew into. ok is false
// when the access unit produced no picture yet. The texture's ID and handle
// change only when it rotates to the other slot; its Version increases each
// time a picture is drawn. Decode is not safe to call concurrently with itself
// or Close.
func (d *Decoder) Decode(accessUnit []byte, dest Rect) (Frame, bool, error) {
	if d == nil || d.closed {
		return Frame{}, false, nil
	}
	picture, ok, err := d.decoder.Decode(accessUnit, media.Rect{X: dest.X, Y: dest.Y, Width: dest.Width, Height: dest.Height})
	if err != nil || !ok {
		return Frame{}, false, err
	}
	d.version++
	if d.version == 0 {
		d.version = 1
	}
	return Frame{
		Texture: gfx.NativeTexture{ID: picture.ID, Handle: picture.Handle, Width: picture.W, Height: picture.H, Version: d.version},
		Updated: Rect{X: picture.Updated.X, Y: picture.Updated.Y, Width: picture.Updated.Width, Height: picture.Updated.Height},
	}, true, nil
}

// ReadPixels copies rect of the current surface into dst as tightly packed
// BGRA rows. It synchronizes with the GPU and is meant for occasional reads
// such as compositing or capture, not for every frame. It is not safe to call
// concurrently with Decode or Close.
func (d *Decoder) ReadPixels(dst []byte, rect Rect) error {
	if d == nil || d.closed {
		return errors.New("video: the decoder is closed")
	}
	return d.decoder.ReadPixels(dst, media.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height})
}

// Close releases the decoder and its shared textures. It is safe to call
// more than once.
func (d *Decoder) Close() error {
	if d == nil || d.closed {
		return nil
	}
	d.closed = true
	return d.decoder.Close()
}
