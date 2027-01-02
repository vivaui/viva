package raster

import (
	"bytes"
	"strconv"
	"testing"
)

func TestRepeatPixelNonAlignedSpan(t *testing.T) {
	pixel := [4]byte{0x5a, 0x66, 0xda, 0xff}
	for _, count := range []int{0, 1, 63, 64, 65, 79, 80, 81, 319, 1024} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			data := bytes.Repeat([]byte{0x37}, count*4+8)
			repeatPixel(data[4:len(data)-4], pixel)
			expected := bytes.Repeat([]byte{0x37}, len(data))
			copy(expected[4:], bytes.Repeat(pixel[:], count))
			if !bytes.Equal(data, expected) {
				t.Fatal("fill failed to preserve the borders or changed a pixel byte")
			}
		})
	}
}

func BenchmarkRepeatedPixelSpan(b *testing.B) {
	pixel := [4]byte{0x5a, 0x66, 0xda, 0xff}
	for _, count := range []int{96, 6400, 480000, 1440000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			pixels := make([]byte, count*4)
			b.SetBytes(int64(len(pixels)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				repeatPixel(pixels, pixel)
			}
		})
	}
}

func TestRepeatPixelIncompleteTail(t *testing.T) {
	pixel := [4]byte{0xa1, 0x73, 0x12, 0xff}
	for n := 257; n <= 259; n++ {
		data := bytes.Repeat([]byte{0x37}, n+8)
		want := bytes.Clone(data)
		copy(want[4:4+n], bytes.Repeat(pixel[:], 65))
		repeatPixel(data[4:4+n], pixel)
		if !bytes.Equal(data, want) {
			t.Fatalf("incorrect tail or border for %d bytes", n)
		}
	}
}
