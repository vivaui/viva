// Package textdiff finds the unchanged ends of successive UTF-8 snapshots.
package textdiff

// Prefix is the length of the longest prefix a and b share, compared a block
// at a time so a long text costs a memory comparison, not a loop over its bytes.
func Prefix(a, b string) int {
	n := min(len(a), len(b))
	at := 0
	for block := 4096; at+block <= n && a[at:at+block] == b[at:at+block]; at += block {
	}
	for at < n && a[at] == b[at] {
		at++
	}
	return at
}

// Suffix is the length of the longest suffix a and b share.
func Suffix(a, b string) int {
	n := min(len(a), len(b))
	at := 0
	for block := 4096; at+block <= n && a[len(a)-at-block:len(a)-at] == b[len(b)-at-block:len(b)-at]; at += block {
	}
	for at < n && a[len(a)-at-1] == b[len(b)-at-1] {
		at++
	}
	return at
}
