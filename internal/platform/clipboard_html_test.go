package platform

import (
	"fmt"
	"strings"
	"testing"
)

func TestClipboardHTMLText(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"utf-8", "<b>加粗</b>", "<b>加粗</b>"},
		{"utf-8 with a mark", "\xEF\xBB\xBF<b>", "<b>"},
		{"padding", "<b>x</b>\x00\x00junk", "<b>x</b>"},
		{"utf-16 little endian", "\xFF\xFE<\x00\x2d\x4e", "<中"},
		{"utf-16 big endian", "\xFE\xFF\x00<\x4e\x2d", "<中"},
		{"half a unit", "\xFF\xFE<\x00x", "<"},
		{"invalid", "a\xFFb", "a\uFFFDb"},
		{"empty", "", ""},
	} {
		if got := ClipboardHTMLText([]byte(tc.data)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCFHTMLFragment(t *testing.T) {
	const headerFormat = "Version:0.9\nStartHTML:%010d\nEndHTML:%010d\nStartFragment:%010d\nEndFragment:%010d\n"
	const front, fragment, back = "<html><body><!--StartFragment-->", "<b>加粗</b>", "<!--EndFragment--></body></html>"
	for _, lineEnding := range []struct{ name, value string }{
		{"CRLF", "\r\n"},
		{"LF", "\n"},
		{"CR", "\r"},
	} {
		t.Run(lineEnding.name, func(t *testing.T) {
			layout := strings.ReplaceAll(headerFormat, "\n", lineEnding.value)
			header := len(fmt.Sprintf(layout, 0, 0, 0, 0))
			start := header + len(front)
			end := start + len(fragment)
			whole := front + fragment + back
			block := func(startHTML, endHTML, startFragment, endFragment int) []byte {
				return []byte(fmt.Sprintf(layout, startHTML, endHTML, startFragment, endFragment) + whole + "\x00")
			}
			for _, tc := range []struct {
				name, want string
				block      []byte
			}{
				{"fragment", fragment, block(header, header+len(whole), start, end)},
				{"no context", fragment, block(-1, -1, start, end)},
				{"fragment past the end", whole, block(header, header+len(whole), start, 1<<20)},
				{"fragment backwards", whole, block(header, header+len(whole), end, start)},
				{"no header", "", []byte("<b>x</b>")},
				{"offsets inside the text", "", []byte("<p>StartFragment:1\nEndFragment:3\n</p>")},
				{"empty", "", nil},
			} {
				if got := CFHTMLFragment(tc.block); got != tc.want {
					t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
				}
			}
		})
	}
}
