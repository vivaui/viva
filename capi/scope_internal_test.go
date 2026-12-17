//go:build darwin || linux || windows

package capi

import "testing"

// A Scroll's reveal target must be inside that area's own subtree: targets
// with the same string key elsewhere in the scope carry a different host path
// and must not match.
func TestPathHasPrefix(t *testing.T) {
	cases := []struct {
		path, prefix []uint32
		want         bool
	}{
		{[]uint32{1}, []uint32{1}, true},
		{[]uint32{1, 2, 3}, []uint32{1}, true},
		{[]uint32{1, 2, 3}, []uint32{1, 2}, true},
		{nil, nil, true},
		{[]uint32{2}, []uint32{1}, false},
		{[]uint32{1, 2}, []uint32{2}, false},
		{[]uint32{1}, []uint32{1, 2}, false},
		{nil, []uint32{1}, false},
	}
	for _, tc := range cases {
		if got := pathHasPrefix(tc.path, tc.prefix); got != tc.want {
			t.Fatalf("pathHasPrefix(%v, %v) = %v, want %v", tc.path, tc.prefix, got, tc.want)
		}
	}
}
