package patchgen

// suffixArray returns the start positions of the suffixes of text in
// lexicographic order. The first entry is the empty suffix, len(text). It is
// the SA-IS algorithm (Nong, Zhang and Chan, 2009): linear in the length of
// text, with four bytes per position, where the qsufsort bsdiff came with needs
// sixteen. len(text) must fit an int32; Write checks it.
func suffixArray(text []byte) []int32 {
	sa := make([]int32, len(text)+1)
	sa[0] = int32(len(text))
	inducedSort(text, sa[1:], 256)
	return sa
}

// inducedSort fills sa with the suffix array of text, whose symbols are below
// alphabet. The end of text sorts before every symbol.
func inducedSort[T byte | int32](text []T, sa []int32, alphabet int) {
	n := len(text)
	switch n {
	case 0:
		return
	case 1:
		sa[0] = 0
		return
	}

	// A suffix is S-type when it sorts before the one that follows it, and
	// L-type otherwise. An LMS suffix is S-type with an L-type one before it.
	small := make([]uint64, n/64+1)
	isSmall := func(i int32) bool { return small[i>>6]>>(uint(i)&63)&1 != 0 }
	for i := n - 2; i >= 0; i-- {
		if text[i] < text[i+1] || (text[i] == text[i+1] && isSmall(int32(i+1))) {
			small[i>>6] |= 1 << (uint(i) & 63)
		}
	}
	isLMS := func(i int32) bool { return i > 0 && isSmall(i) && !isSmall(i-1) }

	counts := make([]int32, alphabet)
	for _, symbol := range text {
		counts[symbol]++
	}
	bucket := make([]int32, alphabet)
	bucketStarts := func() {
		var sum int32
		for symbol, count := range counts {
			bucket[symbol] = sum
			sum += count
		}
	}
	bucketEnds := func() {
		var sum int32
		for symbol, count := range counts {
			sum += count
			bucket[symbol] = sum
		}
	}
	// induce sorts every suffix from the LMS ones already at the ends of their
	// buckets: the L-type ones left to right, then the S-type right to left.
	induce := func() {
		bucketStarts()
		last := int32(n - 1)
		sa[bucket[text[last]]] = last
		bucket[text[last]]++
		for i := range sa {
			if j := sa[i] - 1; j >= 0 && !isSmall(j) {
				symbol := text[j]
				sa[bucket[symbol]] = j
				bucket[symbol]++
			}
		}
		bucketEnds()
		for i := n - 1; i >= 0; i-- {
			if j := sa[i] - 1; j >= 0 && isSmall(j) {
				symbol := text[j]
				bucket[symbol]--
				sa[bucket[symbol]] = j
			}
		}
	}

	// Sort the LMS substrings by inducing from the LMS positions in any order.
	for i := range sa {
		sa[i] = -1
	}
	bucketEnds()
	for i := int32(n - 1); i > 0; i-- {
		if isLMS(i) {
			bucket[text[i]]--
			sa[bucket[text[i]]] = i
		}
	}
	induce()

	// Move them to the front and name them: equal substrings share a name. No
	// two LMS positions are adjacent, so position/2 is a slot of its own.
	var found int32
	for _, position := range sa {
		if isLMS(position) {
			sa[found] = position
			found++
		}
	}
	if found == 0 {
		return // at most one rise and one fall: inducing from the end sorted it all
	}
	names := sa[found:]
	for i := range names {
		names[i] = -1
	}
	sameSubstring := func(a, b int32) bool {
		for offset := int32(0); ; offset++ {
			if a+offset == int32(n) || b+offset == int32(n) {
				return false
			}
			if text[a+offset] != text[b+offset] || isSmall(a+offset) != isSmall(b+offset) {
				return false
			}
			if offset > 0 && (isLMS(a+offset) || isLMS(b+offset)) {
				return isLMS(a+offset) && isLMS(b+offset)
			}
		}
	}
	name, previous := int32(-1), int32(-1)
	for _, position := range sa[:found] {
		if previous < 0 || !sameSubstring(previous, position) {
			name++
		}
		names[position/2] = name
		previous = position
	}
	reduced := make([]int32, 0, found)
	for _, name := range names {
		if name >= 0 {
			reduced = append(reduced, name)
		}
	}

	// Order the LMS suffixes: the names already do when each is used once,
	// otherwise the suffix array of the names does.
	order := make([]int32, found)
	if name+1 == found {
		for i, name := range reduced {
			order[name] = int32(i)
		}
	} else {
		inducedSort(reduced, order, int(name)+1)
	}
	positions := reduced[:0]
	for i := int32(1); i < int32(n); i++ {
		if isLMS(i) {
			positions = append(positions, i)
		}
	}

	// Induce the final order from the sorted LMS suffixes.
	for i := range sa {
		sa[i] = -1
	}
	bucketEnds()
	for i := len(order) - 1; i >= 0; i-- {
		position := positions[order[i]]
		bucket[text[position]]--
		sa[bucket[text[position]]] = position
	}
	induce()
}
