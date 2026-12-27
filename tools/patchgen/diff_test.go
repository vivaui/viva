package patchgen

import (
	"bytes"
	"fmt"
	"math/rand"
	"slices"
	"testing"

	reference "github.com/gabstv/go-bsdiff/pkg/bsdiff"

	"github.com/vivaui/viva/internal/bsdiff"
)

func TestSuffixArraySortsEverySuffix(t *testing.T) {
	texts := [][]byte{
		nil, []byte("a"), []byte("aa"), []byte("ba"), []byte("ab"), []byte("abba"),
		[]byte("mississippi"), bytes.Repeat([]byte("ab"), 65), make([]byte, 200), {255, 0, 255, 0, 0},
	}
	rng := rand.New(rand.NewSource(1))
	for range 400 {
		text := make([]byte, rng.Intn(300))
		symbols := 1 + rng.Intn(5)
		for i := range text {
			text[i] = byte(rng.Intn(symbols) * 60)
		}
		texts = append(texts, text)
	}
	for _, text := range texts {
		want := make([]int32, len(text)+1)
		for i := range want {
			want[i] = int32(i)
		}
		slices.SortFunc(want, func(a, b int32) int { return bytes.Compare(text[a:], text[b:]) })
		if got := suffixArray(text); !slices.Equal(got, want) {
			t.Fatalf("suffixArray(%v) = %v, want %v", text, got, want)
		}
	}
}

// builds returns two versions of a made-up program: the second moves blocks,
// edits bytes throughout and adds new code, as a rebuilt executable does.
func builds(size int) (old, fresh []byte) {
	rng := rand.New(rand.NewSource(int64(size)))
	old = make([]byte, size)
	for i := range old {
		old[i] = byte(rng.Intn(16) * rng.Intn(16))
	}
	for at := 0; at < size; {
		block := min(1+rng.Intn(4096), size-at)
		switch rng.Intn(4) {
		case 0:
			added := make([]byte, block)
			rng.Read(added)
			fresh = append(fresh, added...)
		case 1:
			from := rng.Intn(size - block + 1)
			fresh = append(fresh, old[from:from+block]...)
		}
		start := len(fresh)
		fresh = append(fresh, old[at:at+block]...)
		for i := start; i < len(fresh); i += 1 + rng.Intn(200) {
			fresh[i]++
		}
		at += block
	}
	return old, fresh
}

func TestDiffRoundTrips(t *testing.T) {
	old, fresh := builds(100_000)
	cases := map[string][2][]byte{
		"both empty":       {nil, nil},
		"empty old":        {nil, []byte("brand new content")},
		"empty new":        {[]byte("gone"), nil},
		"one byte":         {[]byte("a"), []byte("b")},
		"identical":        {old, old},
		"rebuilt":          {old, fresh},
		"reverted":         {fresh, old},
		"zeros":            {make([]byte, 5000), make([]byte, 7000)},
		"new past the end": {[]byte("0123456789"), []byte("6789" + "0123456789" + "89")},
	}
	rng := rand.New(rand.NewSource(2))
	for i := range 200 {
		pair := [2][]byte{make([]byte, rng.Intn(120)), make([]byte, rng.Intn(120))}
		for _, data := range pair {
			for j := range data {
				data[j] = byte(rng.Intn(3))
			}
		}
		cases[fmt.Sprintf("random %d", i)] = pair
	}
	for name, data := range cases {
		patch, err := diff(data[0], data[1])
		if err != nil {
			t.Fatalf("%s: diff: %v", name, err)
		}
		got, err := bsdiff.Patch(data[0], patch)
		if err != nil {
			t.Fatalf("%s: patch: %v", name, err)
		}
		if !bytes.Equal(got, data[1]) {
			t.Errorf("%s: the patched data differs from the new data", name)
		}
	}
}

// The faster search must not cost patch size: the patch stays the one go-bsdiff
// writes, byte for byte.
func TestDiffMatchesGoBsdiff(t *testing.T) {
	for _, size := range []int{10, 1000, 50_000, 300_000} {
		old, fresh := builds(size)
		got, err := diff(old, fresh)
		if err != nil {
			t.Fatal(err)
		}
		want, err := reference.Bytes(old, fresh)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%d bytes: the patch (%d bytes) differs from go-bsdiff's (%d bytes)", size, len(got), len(want))
		}
	}
}

// The cost must stay in line with the size: compare the MB/s of the two sizes.
func BenchmarkDiff(b *testing.B) {
	for _, megabytes := range []int{1, 8} {
		b.Run(fmt.Sprintf("%dMB", megabytes), func(b *testing.B) {
			old, fresh := builds(megabytes << 20)
			b.SetBytes(int64(len(fresh)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := diff(old, fresh); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
