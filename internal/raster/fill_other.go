//go:build !amd64

package raster

func fillPixelSpan([]byte, [4]byte) bool { return false }
