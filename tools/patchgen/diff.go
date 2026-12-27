package patchgen

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"

	"github.com/dsnet/compress/bzip2"
)

// diff returns the bsdiff 4 patch from old to fresh, which internal/bsdiff
// applies: a "BSDIFF40" header and three bzip2 streams (control, diff and
// extra).
//
// The matching is Colin Percival's bsdiff, and the patch is byte for byte the
// one github.com/gabstv/go-bsdiff writes, except that a match in the last bytes
// of old may be chosen differently. That package is not used because it grows
// its output by one write at a time, copying the whole patch for each, so its
// cost rises with the square of the patch; it also sorts with sixteen bytes of
// memory per byte of old.
func diff(old, fresh []byte) ([]byte, error) {
	if len(old) >= math.MaxInt32 {
		return nil, fmt.Errorf("patchgen: a file of %d bytes is too large to diff", len(old))
	}
	index := newMatchIndex(old)

	var control []byte
	delta := make([]byte, 0, len(fresh))
	var extra []byte

	var scan, length, position int
	var lastScan, lastPosition, lastOffset int
	for scan < len(fresh) {
		// Find the next match that beats carrying on at the last offset by more
		// than eight bytes. score counts the bytes that offset gets right.
		score := 0
		scan += length
		scored := scan
		for scan < len(fresh) {
			length, position = index.longest(fresh[scan:])
			for ; scored < scan+length; scored++ {
				if at := scored + lastOffset; at < len(old) && old[at] == fresh[scored] {
					score++
				}
			}
			if (length == score && length != 0) || length > score+8 {
				break
			}
			if at := scan + lastOffset; at < len(old) && old[at] == fresh[scan] {
				score--
			}
			scan++
		}
		if length == score && scan != len(fresh) {
			continue
		}

		// Extend the last match forwards and this one backwards, for as long as
		// at least half of the bytes agree.
		forward := 0
		for i, same, best := 0, 0, 0; lastScan+i < scan && lastPosition+i < len(old); {
			if old[lastPosition+i] == fresh[lastScan+i] {
				same++
			}
			i++
			if same*2-i > best*2-forward {
				best, forward = same, i
			}
		}
		backward := 0
		if scan < len(fresh) {
			for i, same, best := 1, 0, 0; scan >= lastScan+i && position >= i; i++ {
				if old[position-i] == fresh[scan-i] {
					same++
				}
				if same*2-i > best*2-backward {
					best, backward = same, i
				}
			}
		}
		// Where the two overlap, split at the point that keeps most bytes equal.
		if overlap := (lastScan + forward) - (scan - backward); overlap > 0 {
			same, best, split := 0, 0, 0
			for i := range overlap {
				if fresh[lastScan+forward-overlap+i] == old[lastPosition+forward-overlap+i] {
					same++
				}
				if fresh[scan-backward+i] == old[position-backward+i] {
					same--
				}
				if same > best {
					best, split = same, i+1
				}
			}
			forward += split - overlap
			backward -= split
		}

		for i := range forward {
			delta = append(delta, fresh[lastScan+i]-old[lastPosition+i])
		}
		extra = append(extra, fresh[lastScan+forward:scan-backward]...)
		control = appendOffset(control, forward)
		control = appendOffset(control, (scan-backward)-(lastScan+forward))
		control = appendOffset(control, (position-backward)-(lastPosition+forward))

		lastScan = scan - backward
		lastPosition = position - backward
		lastOffset = position - scan
	}

	var patch bytes.Buffer
	patch.Write(make([]byte, 32))
	var ends [3]int
	for i, stream := range [][]byte{control, delta, extra} {
		writer, err := bzip2.NewWriter(&patch, &bzip2.WriterConfig{Level: bzip2.BestCompression})
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(stream); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		ends[i] = patch.Len()
	}
	header := append(make([]byte, 0, 32), "BSDIFF40"...)
	header = appendOffset(header, ends[0]-32)
	header = appendOffset(header, ends[1]-ends[0])
	header = appendOffset(header, len(fresh))
	copy(patch.Bytes(), header)
	return patch.Bytes(), nil
}

// appendOffset appends value the way bsdiff writes it: the magnitude in little
// endian, the sign in the high bit of the last byte.
func appendOffset(to []byte, value int) []byte {
	magnitude := uint64(value)
	if value < 0 {
		magnitude = uint64(-value) | 1<<63
	}
	return binary.LittleEndian.AppendUint64(to, magnitude)
}

// matchIndex finds the longest match for some data in old.
type matchIndex struct {
	old    []byte
	sorted []int32 // the suffix array of old, the empty suffix first
	// starts holds, for each pair of bytes, the first entry of sorted whose
	// suffix begins with that pair or a later one. It replaces the first half
	// of every binary search, the part that misses the cache at each step.
	starts []int32
}

func newMatchIndex(old []byte) *matchIndex {
	index := &matchIndex{old: old, sorted: suffixArray(old), starts: make([]int32, 1<<16+1)}
	for i := 0; i+1 < len(old); i++ {
		index.starts[int(old[i])<<8|int(old[i+1])+1]++
	}
	// The empty suffix sorts first, and the suffix of one byte before the pairs
	// that byte begins.
	index.starts[0] = 1
	if len(old) > 0 {
		index.starts[int(old[len(old)-1])<<8]++
	}
	for i := 1; i < len(index.starts); i++ {
		index.starts[i] += index.starts[i-1]
	}
	return index
}

// longest returns the length and the position in old of the longest match for
// the start of data.
func (m *matchIndex) longest(data []byte) (length, position int) {
	low, high := 0, len(m.sorted)-1
	if len(data) >= 2 {
		pair := int(data[0])<<8 | int(data[1])
		low, high = int(m.starts[pair])-1, min(int(m.starts[pair+1]), high)
	}
	for high-low >= 2 {
		middle := low + (high-low)/2
		suffix := m.old[m.sorted[middle]:]
		common := min(len(suffix), len(data))
		if bytes.Compare(suffix[:common], data[:common]) < 0 {
			low = middle
		} else {
			high = middle
		}
	}
	before, after := int(m.sorted[low]), int(m.sorted[high])
	lengthBefore, lengthAfter := commonPrefix(m.old[before:], data), commonPrefix(m.old[after:], data)
	if lengthBefore > lengthAfter {
		return lengthBefore, before
	}
	return lengthAfter, after
}

// commonPrefix counts the bytes a and b begin with alike.
func commonPrefix(a, b []byte) int {
	n := min(len(a), len(b))
	i := 0
	for ; i+8 <= n; i += 8 {
		if different := binary.LittleEndian.Uint64(a[i:]) ^ binary.LittleEndian.Uint64(b[i:]); different != 0 {
			return i + bits.TrailingZeros64(different)/8
		}
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}
