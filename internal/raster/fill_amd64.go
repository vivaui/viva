package raster

import "encoding/binary"

func fillPixelSpan(pixels []byte, pixel [4]byte) bool {
	// The assembly tail writes one complete pixel per iteration.
	if len(pixels) < 256 || len(pixels)%4 != 0 {
		return false
	}
	fillPixels32(pixels, binary.LittleEndian.Uint32(pixel[:]))
	return true
}

//go:noescape
func fillPixels32(pixels []byte, pixel uint32)
