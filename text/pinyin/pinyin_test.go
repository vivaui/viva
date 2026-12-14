package pinyin

import (
	"strings"
	"testing"
)

// The readings the tables give a few characters, as the user meets them:
// simplified and traditional, and the characters that read more than one way.
func TestReading(t *testing.T) {
	for _, test := range [...]struct {
		r     rune
		first string
		more  []string
	}{
		{'北', "bei", nil},
		{'京', "jing", nil},
		{'长', "zhang", []string{"chang"}},
		{'重', "zhong", []string{"chong"}},
		{'乐', "le", []string{"yue"}},
		{'臺', "tai", nil},
		{0x20000, "he", nil},
	} {
		first, more, ok := reading(test.r)
		var others []string
		for _, id := range more {
			others = append(others, syllables[id-0x100])
		}
		if !ok || first != test.first || strings.Join(others, " ") != strings.Join(test.more, " ") {
			t.Errorf("reading(%q) = %q %v %v, want %q %v", test.r, first, others, ok, test.first, test.more)
		}
	}
	for _, r := range []rune{'a', '1', ' ', '🙂', 0x2FFC, 0x30000, -1, 0x110000} {
		if _, _, ok := reading(r); ok {
			t.Errorf("reading(%q) is in the tables", r)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, test := range [...]struct {
		text, keyword string
		match         bool
	}{
		{"北京", "bj", true},
		{"北京", "beijing", true},
		{"北京", "jing", true},
		{"北京", "bjing", true},
		{"北京", "b", true},
		{"北京", "sh", false},
		{"北京", "bjf", false},
		{"北京", "jg", false},
		{"北京", "eij", true},
		{"北京 生产服务器", "scfwq", true},
		{"北京 生产服务器", "shengchan", true},
		{"北京 生产服务器", "shc", false},
		{"北京 生产服务器", "cfwq", true},
		{"北京 生产服务器", "fwq", true},
		{"北京 生产服务器", "bjsc", false},
		{"北京 生产服务器", "bjs", false},
		{"北京生产服务器", "bjsc", true},
		{"重庆", "cq", true},
		{"重庆", "zq", true},
		{"重庆", "chongqing", true},
		{"重庆", "zhongqing", true},
		{"长沙", "cs", true},
		{"长沙", "zs", true},
		{"乐山", "ls", true},
		{"乐山", "ys", true},
		{"银行", "yh", true},
		{"银行", "yhang", true},
		{"银行", "yinhang", true},
		{"银行", "xing", true},
		{"银行", "yinxing", true},
		{"银行", "yinhang", true},
		{"北京Web", "bjweb", true},
		{"北京Web", "BjWeb", true},
		{"北京WEB", "bjweb", true},
		{"北京Web", "webbj", false},
		{"北京 Web", "bjweb", false},
		{"北京 - Web", "bjweb", false},
		{"北京·生产", "bjsc", false},
		{"北京A1", "bja1", true},
		{"北京A1", "a1", true},
		{"北京🙂服务器", "bjfwq", false},
		{"北京🙂服务器", "fwq", true},
		{"web-01", "w", false},
		{"web-01", "web", false},
		{"Web 02", "w2", false},
		{"北京", "", false},
		{"北京", "北", false},
		{"北京", "bj-", false},
		{"北京", "bj.", false},
		{"台北", "tb", true},
		{"台北", "taibei", true},
		{"臺北", "tb", true},
		{"臺北", "taibei", true},
		{"日本", "rb", true},
		{"日本", "riben", true},
		{"上海", "sh", true},
		{"上海", "shanghai", true},
		{"上海", "s", true},
		{"上海", "hai", true},
		{"上海", "shh", false},
		{"上海", "z", false},
		{"重", "zh", true},
		{"重", "ong", true},
		{strings.Repeat("北", 70), "bbbb", true},
		{strings.Repeat("北", 70), "beibeibei", true},
		{strings.Repeat("北", 70), "bj", false},
		{"香港", "xg", true},
		{"香港", "hk", false},
	} {
		if got := Match(test.text, test.keyword); got != test.match {
			t.Errorf("Match(%q, %q) = %v, want %v", test.text, test.keyword, got, test.match)
		}
	}
}

// The keyword may be long and the word long: the state grows past its fixed
// room without losing a match at the far end.
func TestMatchLongWord(t *testing.T) {
	text := strings.Repeat("生产", 100) + "北京"
	if !Match(text, "beijing") || !Match(text, "bj") {
		t.Fatal("a word past the fixed state lost its last characters")
	}
}

// Every reading stays inside the bounds the matcher assumes.
func TestTables(t *testing.T) {
	if len(syllables) < 400 || len(syllables) > 0x100+0xFF {
		t.Fatalf("%d syllables", len(syllables))
	}
	longest := 0
	for i, s := range syllables {
		if i > 0 && syllables[i-1] >= s {
			t.Fatalf("syllables are not sorted at %q", s)
		}
		if len(s) > longest {
			longest = len(s)
		}
	}
	if longest >= offsets {
		t.Fatalf("the longest syllable has %d letters, the state holds %d offsets", longest, offsets)
	}
	if _, _, ok := reading(0); ok {
		t.Fatal("NUL is read")
	}
	for i, alt := range alternates {
		if i > 0 && alternates[i-1].r >= alt.r {
			t.Fatalf("alternates are not sorted at U+%04X", alt.r)
		}
		if _, _, ok := reading(alt.r); !ok {
			t.Fatalf("U+%04X has alternates but no reading", alt.r)
		}
		for _, id := range alt.more {
			if id < 0x100 || int(id-0x100) >= len(syllables) {
				t.Fatalf("U+%04X reads syllable %d", alt.r, id)
			}
		}
	}
	for i, b := range blockIndex {
		if int(b)*256+256 > len(primary) {
			t.Fatalf("block %d of blockIndex runs past primary", i)
		}
	}
	if Version == "" {
		t.Fatal("the tables name no Unicode version")
	}
}

func BenchmarkMatchInitials(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Match("北京-生产环境-数据库主库", "bjsc")
	}
}

func BenchmarkMatchFull(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Match("北京-生产环境-数据库主库", "shengchan")
	}
}

func BenchmarkMatchMiss(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Match("杭州办公室网络设备-core-switch-01", "xyzzy")
	}
}
