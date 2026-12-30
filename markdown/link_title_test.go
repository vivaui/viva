package markdown

import (
	"strings"
	"testing"
)

func TestLinkTitlesKeepClosingParenthesesOutOfText(t *testing.T) {
	for _, title := range []string{`(guide)`, `"use (v2)"`, `'single ) here'`, `"an escaped \" and )"`, `(one \) two)`, `"a title"  `} {
		for _, marker := range []string{"", "!"} {
			var d Document
			const dest = "https://example.org/guide(v2)"
			src := marker + "[Read](" + dest + " " + title + ") next"
			d.Parse(src)
			if len(d.Blocks) != 1 {
				t.Fatalf("unexpected blocks for %s", src)
			}
			spans := d.Spans(&d.Blocks[0])
			if len(spans) != 2 || spans[0].Text != "Read" || spans[1].Text != " next" {
				t.Errorf("unexpected visible text for %q: %+v", src, spans)
				continue
			}
			if marker == "" && spans[0].Link != dest || marker == "!" && spans[0].Image != dest {
				t.Errorf("destination changed for %q: %+v", src, spans[0])
			}
		}
	}
}

func TestLinkTitleRequiresBothClosersWithinBudget(t *testing.T) {
	for _, tail := range []string{`"unfinished)`, `(unfinished)`, `'title' invalid)`, `"` + strings.Repeat("x", 400) + `")`} {
		var d Document
		d.Parse("[Read](https://example.org/ " + tail)
		for _, span := range d.Spans(&d.Blocks[0]) {
			if span.Text == "Read" && span.Link != "" {
				t.Errorf("incomplete title became a link: %+v", span)
			}
		}
	}
}
