package markdown

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// dump writes a document in a compact form: one line per block, its spans
// marked up as {text}, with the style and link after a colon.
func dump(d *Document) string {
	var out strings.Builder
	spans := func(list []Span) {
		for _, span := range list {
			if span.Text == Newline {
				out.WriteString("\\n")
				continue
			}
			out.WriteString("{" + span.Text)
			if span.Style&Bold != 0 {
				out.WriteString(":b")
			}
			if span.Style&Italic != 0 {
				out.WriteString(":i")
			}
			if span.Style&Strike != 0 {
				out.WriteString(":s")
			}
			if span.Style&Mono != 0 {
				out.WriteString(":m")
			}
			if span.Link != "" {
				out.WriteString(" -> " + span.Link)
			}
			out.WriteString("}")
		}
	}
	for index := range d.Blocks {
		b := &d.Blocks[index]
		if b.Quote > 0 {
			fmt.Fprintf(&out, "%s", strings.Repeat(">", b.Quote))
		}
		switch b.Kind {
		case Paragraph:
			fmt.Fprintf(&out, "P%d ", b.Level)
			spans(d.Spans(b))
		case Heading:
			fmt.Fprintf(&out, "H%d ", b.Level)
			spans(d.Spans(b))
		case Item:
			if b.Number > 0 {
				fmt.Fprintf(&out, "N%d.%d ", b.Level, b.Number)
			} else {
				fmt.Fprintf(&out, "I%d ", b.Level)
			}
			spans(d.Spans(b))
		case Code:
			fmt.Fprintf(&out, "CODE[%s] %q", b.Info, b.Text)
		case Rule:
			out.WriteString("RULE")
		case Table:
			cells := d.Cells(b)
			fmt.Fprintf(&out, "TABLE %dx%d", b.Columns, len(cells)/b.Columns)
			for i, cell := range cells {
				if i%b.Columns == 0 {
					out.WriteString(" |")
				}
				out.WriteString(" ")
				spans(d.CellSpans(cell))
				out.WriteString([]string{"", "^", ">"}[[]int{0, 1, 2}[cell.Align]])
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

func parse(src string) string {
	var d Document
	d.Parse(src)
	return dump(&d)
}

func TestAChatAnswerKeepsItsStructure(t *testing.T) {
	src := "## Plan\n" +
		"Run **`ls -la`** first, then check *the logs* (see [docs](https://example.com/a_(b))).\n" +
		"\n" +
		"1. Install it\n" +
		"   - with `brew`\n" +
		"   - or from https://example.com/dl.\n" +
		"2. Restart\n" +
		"\n" +
		"> Note: ~~old~~ is gone\n" +
		"\n" +
		"```bash\nsudo systemctl restart sshd\n```\n" +
		"---\n"
	want := "H2 {Plan}\n" +
		"P0 {Run }{ls -la:b:m}{ first, then check }{the logs:i}{ (see }{docs -> https://example.com/a_(b)}{).}\n" +
		"N0.1 {Install it}\n" +
		"I1 {with }{brew:m}\n" +
		"I1 {or from }{https://example.com/dl -> https://example.com/dl}{.}\n" +
		"N0.2 {Restart}\n" +
		">P0 {Note: }{old:s}{ is gone}\n" +
		"CODE[bash] \"sudo systemctl restart sshd\"\n" +
		"RULE\n"
	if got := parse(src); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Inline HTML renders the tags a note preview is asked for (#3912): known
// formatting tags style their content, a break breaks the line, tags the view
// cannot render keep their content and lose the tag itself, script and style
// lose their content, and a lone less-than stays as typed.
func TestInlineHTMLTags(t *testing.T) {
	for src, want := range map[string]string{
		"a <b>bold</b> word":           "P0 {a }{bold:b}{ word}\n",
		"<strong>strong</strong>":      "P0 {strong:b}\n",
		"an <em>emphasis</em>":         "P0 {an }{emphasis:i}\n",
		"a <s>struck</s> word":         "P0 {a }{struck:s}{ word}\n",
		"<del>gone</del>":              "P0 {gone:s}\n",
		"line<br>break":                "P0 {line}\\n{break}\n",
		"line<br/>break":               "P0 {line}\\n{break}\n",
		"a <code>bit</code>":           "P0 {a }{bit:m}\n",
		"<kbd>Ctrl</kbd>+<kbd>C</kbd>": "P0 {Ctrl:m}{+}{C:m}\n",
		// Unknown and block-level tags lose the tag and keep the text.
		"<div>kept</div>":                                "P0 {kept}\n",
		"a <font color=\"red\">red</font> word":          "P0 {a }{red}{ word}\n",
		"<details><summary>more</summary>text</details>": "P0 {more}{text}\n",
		// Script and style drop their content.
		"a <script>alert(1)</script>word": "P0 {a }{word}\n",
		"<style>p{}</style>after":         "P0 {after}\n",
		// The drop reaches past the opening line: content lines and the
		// closing tag itself stay dropped; text behind the closer on its
		// line starts a new paragraph.
		"a <script>\nalert(1)\n</script>\nword":   "P0 {a }\\n{word}\n",
		"a <style>\np{}\n</style>\nafter":         "P0 {a }\\n{after}\n",
		"a <template>\nx\n</template>\ntail":      "P0 {a }\\n{tail}\n",
		"a <script>\nalert(1)\nno end":            "P0 {a }\n",
		"a <script>\nalert(1)\n</script> tail\nb": "P0 {a }\nP0 {tail}\\n{b}\n",
		// Nested formatting keeps both.
		"<b>bold <i>and italic</i></b>": "P0 {bold :b}{and italic:b:i}\n",
		// Markdown inside the tag keeps working.
		"<b>bold **kept**</b>": "P0 {bold :b}{kept:b}\n",
		// A closing tag without its greater-than is not a closing tag: the
		// content stays styled and the half tag itself is dropped.
		"a <b>x</b": "P0 {a }{x:b}\n",
		// A raw element keeps its content as typed and loses its own tags; the
		// half closing tag itself is dropped and the text after it still
		// shows. Markdown, references and inner tags inside pre are not read,
		// and a whole pre spans lines with its tags gone.
		"<pre>x</pre":                         "P0 {x}\n",
		"<pre>x</pre>y":                       "P0 {x}{y}\n",
		"<pre>\ncode\n</pre>tail":             "P0 {code}\nP0 {tail}\n",
		"<pre>**b** &amp; <b>x</b></pre>":     "P0 {**b** &amp; <b>x</b>}\n",
		"<pre>\n**b** &amp; <b>x</b>\n</pre>": "P0 {**b** &amp; <b>x</b>}\n",
		"<pre>\nfoo </pre> bar":               "P0 {foo }{bar}\n",
		// A self-closing element holds no content.
		"<pre/>next":              "P0 {next}\n",
		"<b/>next":                "P0 {next}\n",
		"<script/>next":           "P0 {next}\n",
		"a <b>y</b z":             "P0 {a }{y:b}{ z}\n",
		"<style>x</style":         "P0 \n",
		"a <script>x</script foo": "P0 {a }{ foo}\n",
		// A lone less-than, or a half tag in a message still arriving, is text.
		"a < b":             "P0 {a < b}\n",
		"1<2 and 3>2":       "P0 {1<2 and 3>2}\n",
		"a <b half tag":     "P0 {a <b half tag}\n",
		"<b>still arriving": "P0 {still arriving:b}\n",
		// An image tag disappears; it holds no text.
		"see <img src=\"x.png\"> that": "P0 {see }{ that}\n",
		// Attributes may be quoted and hold spaces or greater-thans.
		"<a href=\"x>y\">link</a>": "P0 {link}\n",
		// Case folding matches the tag without building a folded string, so
		// upper-case tags keep the warm parse allocation-free.
		"a <B>bold</B> word":             "P0 {a }{bold:b}{ word}\n",
		"a <FONT color=\"red\">x</FONT>": "P0 {a }{x}\n",
		// The closing tag's name must end at its boundary: </bold is not
		// </b, and </b-card is not </b; an unmatched closing tag disappears
		// from the text instead of showing.
		"<b>x</bold>y":                       "P0 {x:b}{y:b}\n",
		"<script>a</scripts>b":               "P0 \n",
		"<b-card>hello</b-card>":             "P0 {hello}\n",
		"<code-block>x</code-block>":         "P0 {x}\n",
		"<script-x>hidden</script-x>visible": "P0 {hidden}{visible}\n",
		"<b=bad>x</b=bad>":                   "P0 {<b=bad>x</b=bad>}\n",
		// A stray closing tag is dropped, and one inside content that another
		// element took leaves only the text around it.
		"<b><i>x</b></i>":          "P0 {x:b:i}\n",
		"<i>a<b>b</i>c</b>d":       "P0 {a:i}{b:b:i}{c}{d}\n",
		"hello</div>":              "P0 {hello}\n",
		"<b>x</b></i>y":            "P0 {x:b}{y}\n",
		"<div>\nx\n</div>":         "P0 \\n{x}\n",
		"<details>\nx\n</details>": "P0 \\n{x}\n",
		"<b>\nx\n</b>":             "P0 \\n{x}\n",
		// Same-name openers nest; the closing tag at the matching depth ends
		// the element, and a stray one after it disappears.
		"<b>a<b>b</b>c</b>d":       "P0 {a:b}{b:b}{c:b}{d}\n",
		"<div><div>x</div></div>y": "P0 {x}{y}\n",
		// A mismatched closer ends nothing: it disappears and the content
		// keeps its style to the matching closer or the end.
		"<b>a<i>b</i>c</b>d": "P0 {a:b}{b:b:i}{c:b}{d}\n",
		"<b>a<i>b</b>c":      "P0 {a:b}{b:b:i}{c}\n",
		// A nested pre's content stays as typed: same-name openers nest to
		// the matching closer, the inner tags stay text, and an unclosed
		// opener inside does not hold the lines after the outer element.
		"<pre>a<pre>b</pre>c</pre>\nnext": "P0 {a<pre>b</pre>c}\\n{next}\n",
		"<pre>\na<pre>b\n</pre>\nnext":    "P0 {a<pre>b}\nP0 {next}\n",
		// Comments are not shown, on one line or past it.
		"a <!-- hidden --> b":   "P0 {a }{ b}\n",
		"a <!--\nhidden\n--> b": "P0 {a }\nP0 {b}\n",
	} {
		if got := parse(src); got != want {
			t.Errorf("%q:\ngot  %swant %s", src, got, want)
		}
	}
}

func TestTextThatIsNotClosedStaysAsTyped(t *testing.T) {
	// A message is parsed while it is still arriving: whatever has not been
	// closed yet must read as the text it is, and a fence stays open.
	for src, want := range map[string]string{
		"a **half bold":      "P0 {a **half bold}\n",
		"1 * 2 * 3":          "P0 {1 * 2 * 3}\n",
		"call snake_case_x":  "P0 {call snake_case_x}\n",
		"`open":              "P0 {`open}\n",
		"```go\nfmt.Println": "CODE[go] \"fmt.Println\"\n",
		"```go\n":            "CODE[go] \"\"\n",
	} {
		if got := parse(src); got != want {
			t.Errorf("%q:\ngot  %swant %s", src, got, want)
		}
	}
}

func TestInlineCharacterReferences(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{"documentation indent", "&nbsp;&nbsp;&nbsp;&nbsp;(...)  Matches the expression.", "P0 {\u00a0\u00a0\u00a0\u00a0(...)  Matches the expression.}\n"},
		{"number and name", "A&#160;B &#x1F680; &NotEqualTilde; &semi;", "P0 {A\u00a0B 🚀 ≂̸ ;}\n"},
		{"expanding names", "&nLt;&nGt;", "P0 {\u226a\u20d2\u226b\u20d2}\n"},
		{"malformed references", "&notit; &noti; &copy &#160 &#12345678; &;", "P0 {&notit; &noti; &copy &#160 &#12345678; &;}\n"},
		{"invalid code points", "&#0; &#xD800; &#x110000;", "P0 {� � �}\n"},
		{"decoded once as text", "&amp;nbsp; &#42;word&#42;", "P0 {&nbsp; *word*}\n"},
		{"escaped ampersand", `\&nbsp;`, "P0 {&nbsp;}\n"},
		{"link text and emphasis", "[a &amp; b](https://example.com) **A&nbsp;B**", "P0 {a & b -> https://example.com}{ }{A\u00a0B:b}\n"},
		{"code", "`&nbsp;`\n\n```\n&nbsp;\n```", "P0 {&nbsp;:m}\nCODE[] \"&nbsp;\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parse(tc.source); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOnlyWebAndMailLinksAreKept(t *testing.T) {
	for _, dest := range []string{"javascript:alert(1)", "file:///etc/passwd", "ssh://host", "./local.md", "data:text/html,x"} {
		got := parse("[click me](" + dest + ")")
		if got != "P0 {click me}\n" {
			t.Errorf("destination %q produced %q, want the label as plain text", dest, got)
		}
	}
	for _, dest := range []string{"http://a.b/c", "HTTPS://A.B", "mailto:a@b.c"} {
		if got := parse("[x](" + dest + ")"); !strings.Contains(got, "-> "+dest) {
			t.Errorf("destination %q was dropped: %q", dest, got)
		}
	}
}

func TestAVeryLongAddressIsNotMadeALink(t *testing.T) {
	var d Document
	d.Parse("http://" + strings.Repeat("a", 5000))
	for _, span := range d.Spans(&d.Blocks[0]) {
		if len(span.Link) > maxLink || !SafeLink(span.Link) && span.Link != "" {
			t.Fatalf("a link of %d bytes was kept", len(span.Link))
		}
	}
}

func TestListsNestByIndentAndKeepTheirParagraphs(t *testing.T) {
	src := "- a\n  - b\n    - c\n  - d\n- e\n\n1. one\n\n   more of one\n\n2. two\n   continued\n"
	want := "I0 {a}\nI1 {b}\nI2 {c}\nI1 {d}\nI0 {e}\n" +
		"N0.1 {one}\nP1 {more of one}\nN0.2 {two}\\n{continued}\n"
	if got := parse(src); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestACodeBlockInsideAListLosesTheListsIndent(t *testing.T) {
	src := "1. Run:\n   ```sh\n   ls\n     -la\n   ```\n2. Done\n"
	want := "N0.1 {Run:}\nCODE[sh] \"ls\\n  -la\"\nN0.2 {Done}\n"
	if got := parse(src); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTablesHaveAlignedCellsAndPadShortRows(t *testing.T) {
	src := "| Name | Port | Note |\n|:--|--:|:-:|\n| ssh | 22 |\n| **web** | 80 | ok | extra |\n\nafter"
	want := "TABLE 3x3 | {Name} {Port}> {Note}^ | {ssh} {22}> ^ | {web:b} {80}> {ok}^\nP0 {after}\n"
	if got := parse(src); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	// A pipe in running text is not a table.
	if got := parse("a | b\nc | d"); strings.Contains(got, "TABLE") {
		t.Errorf("text with pipes became a table: %q", got)
	}
}

func TestEveryPrefixOfADocumentParses(t *testing.T) {
	src := "# T\n- **a** `b` [c](https://d.e)\n> q\n```x\ny\n```\n| a | b |\n|---|---|\n| 1 | 2 |\n\u4e2d\u6587 **\u7c97**\n"
	var d Document
	for end := 0; end <= len(src); end++ {
		if !utf8.ValidString(src[:end]) {
			continue
		}
		d.Parse(src[:end])
		for index := range d.Blocks {
			b := &d.Blocks[index]
			for _, span := range d.Spans(b) {
				if span.Text == "" {
					t.Fatalf("prefix %d has an empty span in block %d", end, index)
				}
			}
		}
	}
}

func TestParsingAgainDoesNotAllocate(t *testing.T) {
	// Upper-case and unknown mixed-case tag names fold without building a
	// new string, and pre keeps its content as a slice of the source.
	src := strings.Repeat("## Title\nSome **bold** and `code` with [a link](https://example.com).\n"+
		"- item *one* <B>bold</B> <I>italic</I>\n- item two <X-Tag>kept</X-Tag>\n"+
		"> quote <PRE>raw **x** &amp; <b>y</b></PRE> <!-- hidden -->\n"+
		"<DIV>block</DIV>\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```go\ncode\n```\n", 20)
	var d Document
	d.Parse(src)
	if allocs := testing.AllocsPerRun(20, func() { d.Parse(src) }); allocs != 0 {
		t.Errorf("a warm Parse allocates %v times", allocs)
	}
}

// A document that ends inside a dropped or raw element, or whose table cell
// set a drop, must not carry that state into the next text it parses.
func TestParseAfterDroppedElementStartsClean(t *testing.T) {
	sources := []string{
		"<script>\nalert(1)\n</script>",
		"<script>\nalert(1)",
		"<style>p{}\n</style>",
		"<pre>\ncode\n</pre>",
		"<pre>\ncode",
		"a <!-- hidden",
	}
	nexts := []string{
		"# Title\nbody",
		"# Title\n\n- a\n\n| a | b |\n|---|---|\n| 1 | 2 |",
		"| a <script>x | b |\n|---|---|\n| c | d |\nafter",
	}
	for _, src := range sources {
		for _, next := range nexts {
			var d Document
			d.Parse(src)
			d.Parse(next)
			var fresh Document
			fresh.Parse(next)
			if !same(&d, &fresh) {
				t.Errorf("after %q, parsing %q gave\n%s\nwant\n%s", src, next, dump(&d), dump(&fresh))
			}
		}
	}
}

// Reset and the Append calls forget the drop state of the text before them.
func TestResetAndBuildForgetDroppedState(t *testing.T) {
	var d Document
	d.Parse("<script>\nalert(1)")
	d.Reset()
	var fresh Document
	fresh.Parse("# Title\nbody")
	d.Parse("# Title\nbody")
	if !same(&d, &fresh) {
		t.Errorf("after Reset:\n%s\nwant\n%s", dump(&d), dump(&fresh))
	}

	d.Parse("<pre>\ncode")
	d.AppendRule(0)
	d.Parse("# Title\nbody")
	if got, want := dump(&d), "H1 {Title}\nP0 {body}\n"; got != want {
		t.Errorf("after Append:\ngot  %q\nwant %q", got, want)
	}
}

// A table cell is an inline unit of its own: what it drops stays in the cell
// and the rows and lines after it stay visible.
func TestTableCellsDoNotLeakDropState(t *testing.T) {
	for src, want := range map[string]string{
		"| a <script>x | b |\n|---|---|\n| c | d |\nafter": "TABLE 2x2 | {a } {b} | {c} {d}\nP0 {after}\n",
		"| a <pre>x | b |\n|---|---|\n| c | d |\nafter":    "TABLE 2x2 | {a }{x} {b} | {c} {d}\nP0 {after}\n",
		"| a <!-- x | b |\n|---|---|\n| c | d |\nafter":    "TABLE 2x2 | {a } {b} | {c} {d}\nP0 {after}\n",
	} {
		if got := parse(src); got != want {
			t.Errorf("%q:\ngot  %q\nwant %q", src, got, want)
		}
	}
}

// Text that follows a dropped element on its closing line keeps the quote and
// list level of the lines around it.
func TestDroppedContentKeepsBlockStructure(t *testing.T) {
	for src, want := range map[string]string{
		"> a <script>\n> b\n> </script> tail": ">P0 {a }\n>P0 {tail}\n",
		"> <pre>\n> code\n> </pre> tail":      ">P0 {code}\n>P0 {tail}\n",
		"- a <script>\n  b\n  </script> tail": "I0 {a }\nP1 {tail}\n",
		"> # <pre>\n> raw **b**\n> </pre>":    ">H1 \n>P0 {raw **b**}\n",
	} {
		if got := parse(src); got != want {
			t.Errorf("%q:\ngot  %q\nwant %q", src, got, want)
		}
	}
}

// An element's inner drop state that the line closed does not outlive its
// content, while one that reaches past the line still drops the lines after.
func TestInnerDropStateStaysInsideItsElement(t *testing.T) {
	for src, want := range map[string]string{
		"a <b>a <script>x</b>\nnext": "P0 {a }{a :b}\\n{next}\n",
		"<b>a<script>x</b>\nnext":    "P0 {a:b}\\n{next}\n",
		"<b>a<script>x\nnext":        "P0 {a:b}\n",
	} {
		if got := parse(src); got != want {
			t.Errorf("%q:\ngot  %q\nwant %q", src, got, want)
		}
	}
}

// same reports whether two documents hold the same blocks, spans and cells.
func same(a, b *Document) bool {
	if len(a.Blocks) != len(b.Blocks) || len(a.spans) != len(b.spans) || len(a.cells) != len(b.cells) {
		return false
	}
	for index := range a.Blocks {
		if a.Blocks[index] != b.Blocks[index] {
			return false
		}
	}
	for index := range a.spans {
		if a.spans[index] != b.spans[index] {
			return false
		}
	}
	for index := range a.cells {
		if a.cells[index] != b.cells[index] {
			return false
		}
	}
	return true
}

// A text that is still arriving is parsed from the block that was open, and
// what that gives must be what parsing the text from nothing gives: a streamed
// answer is read as it grows, one delta at a time.
func TestATextThatGrowsParsesAsItWouldFromNothing(t *testing.T) {
	for _, src := range []string{
		"# T\n- **a** `b` [c](https://d.e)\n> q\n```x\ny\n```\n| a | b |\n|---|---|\n| 1 | 2 |\n中文 **粗**\n",
		"a paragraph that goes on\nand on\n\n- item\n  - nested\n    continued\n\n```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```\ntail\n",
		"1. one\n2. two\n\n> quoted\n> > deeper\n\n---\n\n| h |\n|---|\n| a |\n| b |\n",
		"```\nunclosed code\nstill streaming",
		"a <script>\nalert(1)\n</script> tail\nb\n",
		"<pre>\n**raw** &amp; <b>x</b>\n</pre>\ntail\n",
		"<pre>\nfoo </pre> bar\n",
		"| a <script>x | b |\n|---|---|\n| c | d |\n\nafter\n",
		"<b>a<script>x</b>\nnext\n",
		"a <!--\nhidden\n--> b\n",
		"<b-card>x</b-card> <B>y</B>\n",
		"",
	} {
		var grown Document
		for end := 0; end <= len(src); end++ {
			if !utf8.ValidString(src[:end]) {
				continue
			}
			grown.Parse(src[:end])
			var fresh Document
			fresh.Parse(src[:end])
			if !same(&grown, &fresh) {
				t.Fatalf("%q at %d bytes:\ngrown %s\nfresh %s", src, end, dump(&grown), dump(&fresh))
			}
			// The mark is a place inside the text, and a longer text is parsed
			// from it: never from before the text or past its end.
			if grown.mark.pos < 0 || grown.mark.pos > end || grown.mark.blocks > len(grown.Blocks) {
				t.Fatalf("%q at %d bytes: mark %+v is not a place in the text", src, end, grown.mark)
			}
			if end > 0 && grown.mark.pos == 0 && len(grown.Blocks) > 1 {
				t.Fatalf("%q at %d bytes: no mark was taken inside the text", src, end)
			}
		}
		// A text that is not a longer version of the last one starts over.
		var fresh Document
		fresh.Parse("something else entirely")
		grown.Parse("something else entirely")
		if !same(&grown, &fresh) {
			t.Fatalf("%q replaced by other text:\ngrown %s\nfresh %s", src, dump(&grown), dump(&fresh))
		}
		grown.Parse(src[:len(src)/2])
		fresh.Parse(src[:len(src)/2])
		if !same(&grown, &fresh) {
			t.Fatalf("%q cut short:\ngrown %s\nfresh %s", src, dump(&grown), dump(&fresh))
		}
	}
}

func BenchmarkParseGrown(b *testing.B) {
	src := strings.Repeat("## Title\nSome **bold** and `code` with [a link](https://example.com).\n- item *one*\n- item two\n> quote\n", 400)
	var d Document
	d.Parse(src)
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		d.Parse(src + " and one more line of the answer")
	}
}

func TestHostileTextCostsLinearTime(t *testing.T) {
	// Without a budget each of these is quadratic: every opener scans to the
	// end of the line for a closer that is not there.
	for _, unit := range []string{"*a ", "[", "`", "_x", "~~", "[a](b ", "**", "<b>", "</b", "<div>", "<pre>", "<script>", "<style>", "</b>", "<b-card>", "<!--"} {
		src := strings.Repeat(unit, 200000)
		var d Document
		start := time.Now()
		d.Parse(src)
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("%q repeated took %v", unit, elapsed)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "# h\n- a\n  - b\n", "**a** _b_ `c` [d](https://e)", "```\ncode", "| a |\n|---|\n| b |",
		"> > q\n> r", "1. a\n2) b", "[a]((b)", "\\*x\\*", "~~a~~ ***b***", "http://a.b/(c).",
		"<b>x</b", "<pre>x</pre", "<script>\nalert(1)\n</script>tail", "<b>a<i>b</b>c</b>d",
		"<style>p{}\nbody{}</style>x", "a <b>y</b z", "</b", "<B>bold</B>", "x<br/>y",
		"<pre>a<pre>b</pre>c</pre>\nnext", "<pre>\na<pre>b\n</pre>\nnext", "<pre>x</pre>",
		"<b-card>x</b-card>", "<div>\nx\n</div>", "<pre>**x**</pre>", "a <!--\nx\n--> b",
		"<pre>\nfoo </pre> bar", "<b><i>x</b></i>", "<b/>x", "<b=bad>x",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		var d Document
		// A text is read as it arrives, one piece at a time: every prefix of it
		// must parse to what parsing that prefix from nothing gives.
		for end := 0; end <= len(src); end++ {
			if !utf8.ValidString(src[:end]) {
				continue
			}
			d.Parse(src[:end])
			var fresh Document
			fresh.Parse(src[:end])
			if !same(&d, &fresh) {
				t.Fatalf("%q at %d bytes:\ngrown %s\nfresh %s", src, end, dump(&d), dump(&fresh))
			}
		}
		d.Parse(src)
		last := 0
		for index := range d.Blocks {
			b := &d.Blocks[index]
			if b.Start < last || b.End < b.Start || b.End > len(src) {
				t.Fatalf("block %d range %d..%d after %d in %d bytes", index, b.Start, b.End, last, len(src))
			}
			last = b.End
			for _, span := range d.Spans(b) {
				if span.Link != "" && !SafeLink(span.Link) {
					t.Fatalf("unsafe link %q kept", span.Link)
				}
			}
			for _, cell := range d.Cells(b) {
				d.CellSpans(cell)
			}
			if b.Kind == Table && b.Columns < 1 {
				t.Fatalf("table without columns")
			}
		}
	})
}

func BenchmarkParse(b *testing.B) {
	src := strings.Repeat("## Title\nSome **bold** and `code` with [a link](https://example.com).\n- item *one*\n- item two\n> quote\n\n```go\ncode\n```\n", 40)
	var d Document
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		d.Parse(src)
	}
}

// The range of each block is the text of its own lines: re-parsing just that
// range gives back the same kind, so the ranges name the right bytes whatever
// the block is made of.
func TestBlockRangesNameTheLinesOfTheirBlocks(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"# Title\n\nfirst\nsecond\n\n- a\n- b\n\n```go\nx := 1\n\n```\n\n| h |\n|---|\n| c |\n\n---\n", []string{
			"# Title", "first\nsecond", "- a", "- b", "```go\nx := 1\n\n```", "| h |\n|---|\n| c |", "---"}},
		{"中文段落\r\n续行\r\n\r\n> 引用\r\n", []string{"中文段落\r\n续行", "> 引用"}},
		{"```\nunclosed\ncode", []string{"```\nunclosed\ncode"}},
		{"no trailing break", []string{"no trailing break"}},
		{"", nil},
	}
	for _, c := range cases {
		var d Document
		d.Parse(c.src)
		if len(d.Blocks) != len(c.want) {
			t.Fatalf("%q: %d blocks, want %d", c.src, len(d.Blocks), len(c.want))
		}
		last := 0
		for i, b := range d.Blocks {
			if b.Start < last || b.End < b.Start || b.End > len(c.src) {
				t.Fatalf("%q block %d: range %d..%d after %d", c.src, i, b.Start, b.End, last)
			}
			if got := c.src[b.Start:b.End]; got != c.want[i] {
				t.Errorf("%q block %d = %q, want %q", c.src, i, got, c.want[i])
			}
			last = b.End
		}
	}
}

func TestAnImageIsASpanWithItsDestination(t *testing.T) {
	var d Document
	d.Parse("see ![the diagram](docs/arch.png) and [![build](https://x/badge.svg)](https://x/ci)")
	var images []Span
	for _, span := range d.Spans(&d.Blocks[0]) {
		if span.Image != "" {
			images = append(images, span)
		}
	}
	if len(images) != 2 {
		t.Fatalf("images = %+v", images)
	}
	if images[0].Image != "docs/arch.png" || images[0].Text != "the diagram" || images[0].Link != "" {
		t.Errorf("first image %+v", images[0])
	}
	if images[1].Image != "https://x/badge.svg" || images[1].Link != "https://x/ci" {
		t.Errorf("a linked badge %+v", images[1])
	}
}

func TestAnImageWithoutADestinationIsItsAltText(t *testing.T) {
	var d Document
	d.Parse("![the diagram]() and ![](docs/arch.png)")
	if len(d.Blocks) != 1 {
		t.Fatalf("%d blocks", len(d.Blocks))
	}
	var withoutDest, withoutAlt Span
	for _, span := range d.Spans(&d.Blocks[0]) {
		switch {
		case span.Text == "the diagram":
			withoutDest = span
		case span.Image == "docs/arch.png":
			withoutAlt = span
		}
	}
	if withoutDest.Image != "" || withoutDest.Text != "the diagram" {
		t.Errorf("an image with no destination is %+v, want its alt text", withoutDest)
	}
	if withoutAlt.Image != "docs/arch.png" || withoutAlt.Text != "" {
		t.Errorf("an image with no alt text is %+v", withoutAlt)
	}
}

func TestAnImageWhoseDestinationIsNotClosedStaysText(t *testing.T) {
	var d Document
	d.Parse("![alt](docs/arch.png")
	if len(d.Blocks) != 1 {
		t.Fatalf("%d blocks", len(d.Blocks))
	}
	for _, span := range d.Spans(&d.Blocks[0]) {
		if span.Image != "" {
			t.Fatalf("an unclosed image parsed as %+v", span)
		}
	}
}

func TestAnImageKeepsADestinationThatALinkWouldRefuse(t *testing.T) {
	var d Document
	d.Parse("[![diagram](docs/arch.png)](javascript:alert(1))")
	var image Span
	for _, span := range d.Spans(&d.Blocks[0]) {
		if span.Image != "" {
			image = span
		}
	}
	if image.Image != "docs/arch.png" || image.Text != "diagram" {
		t.Fatalf("image = %+v", image)
	}
	if image.Link != "" {
		t.Errorf("an unsafe link destination was kept: %+v", image)
	}
}

func TestImagesAreParsedInsideTableCells(t *testing.T) {
	var d Document
	d.Parse("| ![icon](docs/i.png) | b |\n|---|---|\n| c | d |")
	if len(d.Blocks) != 1 || d.Blocks[0].Kind != Table {
		t.Fatalf("blocks = %+v", d.Blocks)
	}
	var found bool
	for _, cell := range d.Cells(&d.Blocks[0]) {
		for _, span := range d.CellSpans(cell) {
			if span.Image == "docs/i.png" && span.Text == "icon" {
				found = true
			}
		}
	}
	if !found {
		t.Error("no image span in the table cells")
	}
}

// Reset and the Append calls replace what the last Parse read, so a Parse of a
// longer version of that text afterwards parses it from nothing rather than
// resuming from a mark the built blocks overwrote.
func TestParseAfterBuildStartsOver(t *testing.T) {
	var d Document
	d.Parse("first paragraph\n\nsecond")
	d.Reset()
	d.AppendHeading(0, 1, []Span{{Text: "built"}})
	d.AppendParagraph(0, 0, []Span{{Text: "by hand"}})
	if d.Source() != "" {
		t.Fatalf("Source after Reset and Append = %q, want empty", d.Source())
	}
	d.Parse("first paragraph\n\nsecond and more")
	var want Document
	want.Parse("first paragraph\n\nsecond and more")
	if len(d.Blocks) != len(want.Blocks) {
		t.Fatalf("blocks = %d, want %d", len(d.Blocks), len(want.Blocks))
	}
	for i := range want.Blocks {
		if d.Blocks[i].Kind != want.Blocks[i].Kind || spansText(d.Spans(&d.Blocks[i])) != spansText(want.Spans(&want.Blocks[i])) {
			t.Fatalf("block %d = %v %q, want %v %q", i, d.Blocks[i].Kind, spansText(d.Spans(&d.Blocks[i])), want.Blocks[i].Kind, spansText(want.Spans(&want.Blocks[i])))
		}
	}
}

func spansText(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func TestSafeLink(t *testing.T) {
	for _, ok := range []string{"http://a.b", "HTTPS://A.B/c", "mailto:user@example.com"} {
		if !SafeLink(ok) {
			t.Errorf("SafeLink(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{
		"", "./rel.md", "#anchor", "app://open", "javascript:alert(1)",
		"http://a b", "http://a\tb", "http://a\x7fb", "http://a\x00b",
		"https://" + strings.Repeat("a", maxLink),
	} {
		if SafeLink(bad) {
			t.Errorf("SafeLink(%q) = true, want false", bad)
		}
	}
}

func TestParseWithOptionsAllowLink(t *testing.T) {
	src := "[rel](./guide.md) [hash](#intro) [app](note://42) [bad](javascript:x) [web](https://viva.dev)"
	if got := parse(src); got != "P0 {rel}{ }{hash}{ }{app}{ }{bad}{ }{web -> https://viva.dev}\n" {
		t.Fatalf("default Parse kept unexpected link: %q", got)
	}

	var d Document
	d.ParseWithOptions(src, ParseOptions{
		AllowLink: func(dest string) bool {
			return SafeLink(dest) || strings.HasPrefix(dest, "./") || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "note://")
		},
	})
	spans := d.Spans(&d.Blocks[0])
	want := map[string]string{
		"rel":  "./guide.md",
		"hash": "#intro",
		"app":  "note://42",
		"bad":  "",
		"web":  "https://viva.dev",
	}
	for _, sp := range spans {
		if exp, ok := want[sp.Text]; ok && sp.Link != exp {
			t.Errorf("span %q link = %q, want %q", sp.Text, sp.Link, exp)
		}
	}

	// Basic structural checks still run before AllowLink is called.
	called := 0
	permOpts := ParseOptions{
		AllowLink: func(dest string) bool {
			called++
			return true
		},
	}
	for _, invalid := range []string{
		"[empty]()",
		"[empty-angle](<>)",
		"[ctrl](note://a\x01b)",
		"[ctrl2](note://a\x1fb)",
		"[del](note://a\x7fb)",
		"[long](note://" + strings.Repeat("a", maxLink) + ")",
	} {
		called = 0
		d.ParseWithOptions(invalid, permOpts)
		if called != 0 {
			t.Errorf("AllowLink was called for structurally invalid %q", invalid)
		}
		for _, sp := range d.Spans(&d.Blocks[0]) {
			if sp.Link != "" {
				t.Errorf("structurally invalid %q kept link %q", invalid, sp.Link)
			}
		}
	}

	// A custom AllowLink that rejects http:// also suppresses bare autolinks.
	d.ParseWithOptions("see http://plain.example and note://ok", ParseOptions{
		AllowLink: func(dest string) bool { return strings.HasPrefix(dest, "note://") },
	})
	for _, sp := range d.Spans(&d.Blocks[0]) {
		if sp.Link != "" {
			t.Errorf("unexpected autolink kept: %+v", sp)
		}
	}

	// Switching between ParseWithOptions and Parse on a growing prefix does
	// not reuse marks from the incompatible link policy.
	prefix := "first [a](note://1)\n\nsecond"
	d.ParseWithOptions(prefix, permOpts)
	d.Parse(prefix + " [b](note://2)")
	for _, b := range d.Blocks {
		for _, sp := range d.Spans(&b) {
			if sp.Link != "" {
				t.Errorf("Parse after ParseWithOptions kept custom link %+v", sp)
			}
		}
	}
}

func TestCustomLinkPolicyRevalidatesEveryBlock(t *testing.T) {
	const src = "[first](note://42)\n\nsecond"
	for _, next := range []string{src, src + " more"} {
		var doc Document
		allow := true
		opts := ParseOptions{AllowLink: func(string) bool { return allow }}
		doc.ParseWithOptions(src, opts)
		if doc.Spans(&doc.Blocks[0])[0].Link == "" {
			t.Fatal("missing initial link")
		}
		allow = false
		doc.ParseWithOptions(next, opts)
		if got := doc.Spans(&doc.Blocks[0])[0].Link; got != "" {
			t.Errorf("stale link %q after policy change", got)
		}
	}
}
