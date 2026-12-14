// Package pinyin matches Chinese text by pinyin, the way the search field of a
// Chinese application does: 北京 is found by "bj", the first letter of each of
// its syllables, and by "beijing", the syllables themselves, and 重庆 is found
// by "cq" as well as "zq", because a character with several readings matches by
// each of them.
//
// It is a package of its own because the reading tables are not free to link:
// an application that never searches Chinese text carries none of them.
package pinyin

//go:generate go run ../../tools/pinyingen -unihan $UNIHAN -out tables.go

import (
	"sort"
	"unicode/utf8"
)

// Match reports whether keyword spells part of text in pinyin. The text is
// read word by word, a word being a run of Han characters, ASCII letters and
// digits. Each Han character contributes the first letter, or the whole, of
// each of its Mandarin readings, and each letter and digit itself, in lower
// case; 生产 spells "sc", "shengchan" and everything in between. The keyword,
// Latin letters or digits in any case, matches when it spells a stretch of a
// word, so "bjweb" matches "北京 Web" and "jing" matches "北京"; "北京 - Web"
// keeps "bjweb" out, since the words are apart.
//
// Only a word with a Han character in it is read this way: text in Latin
// letters keeps its spelling, which the caller's own substring search covers.
// A keyword that is not Latin letters or digits matches nothing, and a Han
// character the tables do not read ends its word.
func Match(text, keyword string) bool {
	if keyword == "" {
		return false
	}
	for i := 0; i < len(keyword); i++ {
		c := keyword[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	var fixed [64]token
	tokens := fixed[:0]
	han := false
	for pos := 0; pos < len(text); {
		r, size := utf8.DecodeRuneInString(text[pos:])
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		if r < utf8.RuneSelf && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			tokens = append(tokens, token{first: alphabet[index(r) : index(r)+1]})
			pos += size
			continue
		}
		if first, more, ok := reading(r); ok {
			tokens = append(tokens, token{first: first, more: more})
			han = true
			pos += size
			continue
		}
		if han && matchWord(tokens, keyword) {
			return true
		}
		tokens = fixed[:0]
		han = false
		pos += size
	}
	return han && matchWord(tokens, keyword)
}

// alphabet reads a digit or a lower-case Latin letter as a one-byte string.
const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"

// index is the place of an ASCII digit or lower-case letter in alphabet.
func index(r rune) int {
	if r >= 'a' {
		return int(r-'a') + 10
	}
	return int(r - '0')
}

// token is one character of a word: its most common reading, a syllable for a
// Han character and the character itself for a letter or a digit, and its
// further readings.
type token struct {
	first string
	more  string
}

// matchWord runs the keyword over the tokens as a set of positions: after each
// keyword character, every (token, offset) it can have been read from. A
// character read by its first letter or by its whole syllable adds the
// positions either spelling leads to, so the two share one pass. The keyword
// may start anywhere, as a substring does, and the position past the last
// token is where a keyword that ends a reading lands.
func matchWord(tokens []token, keyword string) bool {
	if len(tokens) == 0 {
		return false
	}
	count := ((len(tokens)+1)*offsets + 63) / 64
	var fixed [2][8]uint64
	var current, next []uint64
	if count <= 8 {
		current, next = fixed[0][:count], fixed[1][:count]
	} else {
		current, next = make([]uint64, count), make([]uint64, count)
	}
	for i := range tokens {
		current[i/8] |= 0xff << (offsets * (i % 8))
	}
	for pos := 0; pos < len(keyword); pos++ {
		c := keyword[pos]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		clear(next)
		for i, tok := range tokens {
			here := current[i/8] >> (offsets * (i % 8))
			if here&0xff == 0 {
				continue
			}
			for offset := 0; offset < offsets; offset++ {
				if here&(1<<offset) == 0 {
					continue
				}
				readings(tok, func(spelling string) {
					if offset >= len(spelling) || spelling[offset] != c {
						return
					}
					if offset+1 < len(spelling) {
						next[i/8] |= 1 << (offsets*(i%8) + offset + 1)
					} else {
						next[(i+1)/8] |= 1 << (offsets * ((i + 1) % 8))
					}
				})
			}
		}
		current, next = next, current
	}
	for _, bits := range current {
		if bits != 0 {
			return true
		}
	}
	return false
}

// offsets is how far into a reading a position can be: one past the longest
// syllable, so that every position of a token stays inside its own byte of the
// state.
const offsets = 8

// readings calls spell with every way the token's character is read: the
// first letter and the whole of its most common syllable, then the same of
// each of its further readings. A letter or a digit has the one spelling.
func readings(tok token, spell func(string)) {
	spell(tok.first[:1])
	spell(tok.first)
	for _, id := range tok.more {
		if syllable := syllables[id-0x100]; syllable != tok.first {
			spell(syllable[:1])
			spell(syllable)
		}
	}
}

// reading returns the most common syllable of a Han character, its further
// readings, and whether the tables read the character at all.
func reading(r rune) (first, more string, ok bool) {
	if r < 0 || r >= 0x110000 {
		return "", "", false
	}
	id := primary[int(blockIndex[r>>8])<<8|int(r&255)]
	if id == 0 {
		return "", "", false
	}
	at := sort.Search(len(alternates), func(i int) bool { return alternates[i].r >= r })
	if at < len(alternates) && alternates[at].r == r {
		return syllables[id-1], alternates[at].more, true
	}
	return syllables[id-1], "", true
}
