package markdown

import (
	"html"
	"strconv"
	"strings"
	"unicode/utf8"
)

// inline parses the inline formatting of s and appends its spans. style and
// link are what the surrounding text already has.
func (d *Document) inline(s string, style Style, link string, depth int) {
	if depth == 0 {
		// Every search below spends from this budget, so a line made of nothing
		// but unmatched delimiters costs time proportional to its length.
		d.work = 32*len(s) + 4096
	}
	text := 0 // where the plain text not yet emitted begins
	var decoded strings.Builder
	flush := func(end int) {
		value := s[text:end]
		if decoded.Len() != 0 {
			decoded.WriteString(value)
			value = decoded.String()
			decoded.Reset()
		}
		d.emit(value, style, link)
	}
	for i := 0; i < len(s); {
		switch c := s[i]; c {
		case '\\':
			if i+1 < len(s) && isPunct(s[i+1]) {
				flush(i)
				text = i + 1
				i += 2
				continue
			}
		case '&':
			if value, size := characterReference(s[i:]); size != 0 {
				// Keep the decoded text in the same span so it shapes and wraps
				// together with the surrounding word.
				decoded.WriteString(s[text:i])
				decoded.WriteString(value)
				i += size
				text = i
				continue
			}
		case '`':
			n := run(s, i, '`')
			if end := d.findCodeEnd(s, i+n, n); end >= 0 {
				flush(i)
				code := s[i+n : end]
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
					code = code[1 : len(code)-1]
				}
				if code != "" {
					d.spans = append(d.spans, Span{Text: code, Style: style | Mono, Link: link})
				}
				i = end + n
				text = i
				continue
			}
			i += n
			continue
		case '<':
			if tag, end := htmlTagAt(s, i); end > 0 {
				flush(i)
				// Script and style keep no text: their content is not meant to
				// be read. An unclosed one drops the rest of the line. Pre
				// keeps its content as typed and loses the tags themselves,
				// the way a code block does.
				if tag.raw || tag.drop {
					if tag.raw {
						if depth < maxNesting {
							// The content runs from the opening tag to the
							// closing one, as typed. contentEnd pairs
							// same-name openers with their closers by depth,
							// so a nested element's closer belongs to the
							// nesting and a stray one after the element goes
							// with it. A closing tag that never reaches its
							// greater-than is not a closing tag yet: the
							// element keeps up to the half tag, which is
							// dropped, and the text after it still shows. A
							// message that is still arriving keeps what it
							// has so far. The dropped state an inner element
							// of the content leaves behind must not outlive
							// the content.
							saved := d.dropped
							content, close := d.contentEnd(s, end, tag.name)
							if content < len(s) {
								d.inline(s[end:content], style, link, depth+1)
								d.dropped = saved
								i, text = close, close
							} else {
								// The element's content reaches past this
								// line: the lines after it keep as typed
								// until its closing tag shows up.
								d.dropped = tag.name
								d.inline(s[end:], style, link, depth+1)
								i, text = len(s), len(s)
							}
							continue
						}
						// Past the depth bound the element loses only its
						// opening tag: its content parses as the surrounding
						// text, so a deeper opener cannot grow the recursion.
						i, text = end, end
						continue
					}
					closeStart := d.closeTagStart(s, end, tag.name)
					close := len(s)
					if closeStart >= 0 {
						close = d.closeTagEnd(s, closeStart, tag.name)
						if close < 0 {
							// A closing tag without its greater-than drops
							// no more than the half tag itself: the text
							// after it is not the element's content.
							close = closeStart + 2 + len(tag.name)
						}
					} else {
						// The element's content reaches past this line:
						// the lines after it are dropped until its
						// closing tag shows up.
						d.dropped = tag.name
					}
					i, text = close, close
					continue
				}
				if tag.name == "br" {
					// A break ends the visual line where it stands.
					d.spans = append(d.spans, Span{Text: Newline, Style: style, Link: link})
				} else if tag.style != 0 || !tag.void {
					// A known tag restyles what it holds until it closes; an
					// unknown or void one only disappears from the text.
					if depth < maxNesting {
						inner := style
						if tag.style != 0 {
							inner |= tag.style
						}
						// The content stops where the closing tag starts;
						// scanning continues past the whole closing tag. One
						// the text never closes keeps the style to the end: a
						// message that is still arriving.
						content, close := d.contentEnd(s, end, tag.name)
						d.inline(s[end:content], inner, link, depth+1)
						i, text = close, close
						continue
					}
					i, text = end, end
					continue
				}
				i, text = end, end
				continue
			}
		case '*', '_':
			n := run(s, i, c)
			if n <= 3 && depth < maxNesting {
				if end := d.findEmphasisEnd(s, i, n, c); end >= 0 {
					flush(i)
					d.inline(s[i+n:end], style|emphasisStyle(n), link, depth+1)
					i = end + n
					text = i
					continue
				}
			}
			i += n
			continue
		case '~':
			n := run(s, i, '~')
			if n == 2 && depth < maxNesting {
				if end := d.findEmphasisEnd(s, i, n, c); end >= 0 {
					flush(i)
					d.inline(s[i+2:end], style|Strike, link, depth+1)
					i = end + 2
					text = i
					continue
				}
			}
			i += n
			continue
		case '!':
			if i+1 < len(s) && s[i+1] == '[' {
				if labelEnd, dest, end := d.findLink(s, i+1); end >= 0 {
					flush(i)
					d.spans = append(d.spans, Span{Text: s[i+2 : labelEnd], Style: style, Link: link, Image: dest})
					i = end
					text = i
					continue
				}
			}
		case '[':
			if link == "" && depth < maxNesting {
				if labelEnd, dest, end := d.findLink(s, i); end >= 0 {
					flush(i)
					if safeLink(dest) {
						d.inline(s[i+1:labelEnd], style, dest, depth+1)
					} else {
						d.inline(s[i+1:labelEnd], style, "", depth+1)
					}
					i = end
					text = i
					continue
				}
			}
		case 'h':
			if link == "" && (i == 0 || !isWord(s[i-1])) {
				if end := autolinkEnd(s, i); end > 0 {
					flush(i)
					d.spans = append(d.spans, Span{Text: s[i:end], Style: style, Link: s[i:end]})
					i = end
					text = i
					continue
				}
			}
		}
		i++
	}
	flush(len(s))
}

// characterReference recognizes a complete reference starting at an ampersand.
// The longest named reference bounds the lookahead even in unfinished text.
func characterReference(s string) (string, int) {
	const maxLength = len("&CounterClockwiseContourIntegral;")
	end := strings.IndexByte(s[:min(len(s), maxLength)], ';')
	if end < 2 {
		return "", 0
	}
	if s[1] == '#' {
		digits := s[2:end]
		base, limit := 10, 7
		if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
			base, limit = 16, 6
			digits = digits[1:]
		}
		if len(digits) > limit {
			return "", 0
		}
		value, err := strconv.ParseUint(digits, base, 32)
		if err != nil {
			return "", 0
		}
		r := rune(value)
		if r == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		return string(r), end + 1
	}
	for i := 1; i < end; i++ {
		if !isWord(s[i]) {
			return "", 0
		}
	}
	ref := s[:end+1]
	switch ref {
	case "&nbsp;":
		return "\u00a0", end + 1
	// Go's decoder omits these two names because their UTF-8 expansions
	// are longer than the input and cannot be decoded in place.
	case "&nLt;":
		return "\u226a\u20d2", end + 1
	case "&nGt;":
		return "\u226b\u20d2", end + 1
	}
	value := html.UnescapeString(ref)
	// A complete named reference decodes to at most two runes. HTML also
	// accepts some prefixes without a semicolon, leaving a suffix of at
	// least one letter and the semicolon (for example, &noti; -> ¬i;).
	if value == ref || utf8.RuneCountInString(value) > 2 {
		return "", 0
	}
	return value, end + 1
}

func (d *Document) emit(text string, style Style, link string) {
	if text != "" {
		d.spans = append(d.spans, Span{Text: text, Style: style, Link: link})
	}
}

func emphasisStyle(n int) Style {
	switch n {
	case 1:
		return Italic
	case 2:
		return Bold
	}
	return Bold | Italic
}

// run counts the repeats of c at the start of s[i:].
func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// spend takes n from the scanning budget and reports whether any is left.
func (d *Document) spend(n int) bool {
	d.work -= n
	return d.work > 0
}

// findCodeEnd finds the run of exactly n backticks that closes a code span whose
// content starts at from, and returns where it starts, or -1.
func (d *Document) findCodeEnd(s string, from, n int) int {
	for j := from; j < len(s); {
		if !d.spend(1) {
			return -1
		}
		if s[j] != '`' {
			j++
			continue
		}
		m := run(s, j, '`')
		if m == n {
			return j
		}
		j += m
	}
	return -1
}

// findEmphasisEnd finds the closing delimiter of an emphasis that opens at i
// with n characters c, and returns where it starts, or -1. The opener must be
// followed by text and the closer preceded by text; "_" does not open or close
// inside a word, so snake_case stays as it is.
func (d *Document) findEmphasisEnd(s string, i, n int, c byte) int {
	if i+n >= len(s) || isSpace(s[i+n]) {
		return -1
	}
	if c == '_' && i > 0 && isWord(s[i-1]) {
		return -1
	}
	for j := i + n; j < len(s); {
		if !d.spend(1) {
			return -1
		}
		switch s[j] {
		case '\\':
			j += 2
		case '`':
			m := run(s, j, '`')
			if end := d.findCodeEnd(s, j+m, m); end >= 0 {
				j = end + m
			} else {
				j += m
			}
		case c:
			m := run(s, j, c)
			if m == n && j > i+n && !isSpace(s[j-1]) && (c != '_' || j+m >= len(s) || !isWord(s[j+m])) {
				return j
			}
			j += m
		default:
			j++
		}
	}
	return -1
}

// findLink recognizes [label](destination) at s[i]. It returns where the label
// ends (the index of "]"), the destination, and where the whole link ends; end
// is -1 when s[i:] is not a link.
func (d *Document) findLink(s string, i int) (labelEnd int, dest string, end int) {
	depth := 0
	j := i
	for ; j < len(s) && j-i <= 1000; j++ {
		if !d.spend(1) {
			return 0, "", -1
		}
		c := s[j]
		if c == '\\' {
			j++
			continue
		}
		if c == '[' {
			depth++
		} else if c == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
	}
	if j >= len(s) || s[j] != ']' || depth != 0 || j+1 >= len(s) || s[j+1] != '(' {
		return 0, "", -1
	}
	labelEnd = j
	start := j + 2
	parens := 0
	k := start
	for ; k < len(s) && k-start <= maxLink; k++ {
		if !d.spend(1) {
			return 0, "", -1
		}
		c := s[k]
		if c == '(' {
			parens++
		} else if c == ')' {
			if parens == 0 {
				break
			}
			parens--
		} else if c == ' ' || c == '\t' {
			break // a title may follow
		}
	}
	if k >= len(s) {
		return 0, "", -1
	}
	dest = strings.TrimSuffix(strings.TrimPrefix(s[start:k], "<"), ">")
	if s[k] != ')' { // skip the title up to the closing parenthesis
		window := s[k:min(len(s), k+400)]
		if !d.spend(len(window)) {
			return 0, "", -1
		}
		close := strings.IndexByte(window, ')')
		if close < 0 {
			return 0, "", -1
		}
		k += close
	}
	return labelEnd, dest, k + 1
}

// safeLink reports whether dest is a destination worth making clickable.
func safeLink(dest string) bool {
	if dest == "" || len(dest) > maxLink {
		return false
	}
	for i := 0; i < len(dest); i++ {
		if dest[i] <= ' ' || dest[i] == 0x7f {
			return false
		}
	}
	lower := dest
	if len(lower) > 8 {
		lower = lower[:8]
	}
	lower = strings.ToLower(lower)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// autolinkEnd returns where the bare http(s) address starting at s[i] ends, or 0
// if there is none.
func autolinkEnd(s string, i int) int {
	rest := s[i:]
	switch {
	case strings.HasPrefix(rest, "http://"):
		i += 7
	case strings.HasPrefix(rest, "https://"):
		i += 8
	default:
		return 0
	}
	start := i
	for i < len(s) && urlByte(s[i]) && i-start < maxLink-8 {
		i++
	}
	// Trailing punctuation belongs to the sentence, and so does a closing
	// bracket nobody opened.
	for i > start {
		c := s[i-1]
		if strings.IndexByte(".,;:!?'*_~", c) >= 0 {
			i--
			continue
		}
		if c == ')' && strings.Count(s[start:i], "(") < strings.Count(s[start:i], ")") {
			i--
			continue
		}
		if c == ']' && strings.Count(s[start:i], "[") < strings.Count(s[start:i], "]") {
			i--
			continue
		}
		break
	}
	if i <= start {
		return 0
	}
	return i
}

func urlByte(c byte) bool {
	return c > ' ' && c < 0x7f && c != '<' && c != '>' && c != '"' && c != '`' && c != '\\' && c != '|'
}

func isPunct(c byte) bool {
	return c > ' ' && c < 0x7f && !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z')
}

func isWord(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// isAlpha reports whether c is an ASCII letter: a tag name starts with one.
func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// tableSeparator reports how many columns the line at the start of rest declares
// if it is the "---|:---:" line under a table header, and 0 if it is not.
func tableSeparator(rest string) int {
	end := strings.IndexByte(rest, '\n')
	if end < 0 {
		end = len(rest)
	}
	_, line := stripQuote(strings.TrimSuffix(rest[:end], "\r"))
	trimmed, _ := trimIndent(line)
	if strings.IndexByte(trimmed, '|') < 0 {
		return 0
	}
	columns := 0
	ok := true
	eachCell(trimmed, func(cell string) {
		columns++
		cell = strings.TrimSpace(cell)
		cell = strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if cell == "" || strings.Trim(cell, "-") != "" {
			ok = false
		}
	})
	if !ok || columns == 0 || columns > maxColumns {
		return 0
	}
	return columns
}

// eachCell calls fn with the text of every cell of a table row.
func eachCell(row string, fn func(cell string)) {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	start := 0
	for i := 0; i < len(row); i++ {
		switch row[i] {
		case '\\':
			i++
		case '|':
			fn(row[start:i])
			start = i + 1
		}
	}
	if strings.TrimSpace(row[start:]) != "" {
		fn(row[start:])
	}
}

// table reads the table whose header is header and whose separator line starts
// at pos, and returns where the text after it begins.
func (d *Document) table(header, src string, pos, quote, columns int) int {
	var aligns [maxColumns]Align
	count := 0
	sepEnd := strings.IndexByte(src[pos:], '\n')
	if sepEnd < 0 {
		sepEnd = len(src) - pos
	}
	_, sep := stripQuote(strings.TrimSuffix(src[pos:pos+sepEnd], "\r"))
	eachCell(sep, func(cell string) {
		cell = strings.TrimSpace(cell)
		left, right := strings.HasPrefix(cell, ":"), strings.HasSuffix(cell, ":")
		if count >= maxColumns {
			return
		}
		switch {
		case left && right:
			aligns[count] = AlignCenter
		case right:
			aligns[count] = AlignRight
		}
		count++
	})
	pos += sepEnd
	if pos < len(src) {
		pos++
	}
	first := int32(len(d.cells))
	row := func(text string) {
		column := 0
		eachCell(text, func(cell string) {
			if column >= columns {
				return
			}
			lo := int32(len(d.spans))
			d.inline(strings.TrimSpace(cell), 0, "", 0)
			d.cells = append(d.cells, Cell{Align: aligns[column], lo: lo, hi: int32(len(d.spans))})
			column++
		})
		for ; column < columns; column++ {
			at := int32(len(d.spans))
			d.cells = append(d.cells, Cell{Align: aligns[column], lo: at, hi: at})
		}
	}
	row(header)
	for pos < len(src) {
		end := strings.IndexByte(src[pos:], '\n')
		next := len(src)
		if end < 0 {
			end = len(src)
		} else {
			end += pos
			next = end + 1
		}
		_, line := stripQuote(strings.TrimSuffix(src[pos:end], "\r"))
		trimmed, _ := trimIndent(line)
		if trimmed == "" || strings.IndexByte(trimmed, '|') < 0 {
			break
		}
		row(trimmed)
		pos = next
	}
	d.Blocks = append(d.Blocks, Block{Kind: Table, Quote: quote, Columns: columns, lo: first, hi: int32(len(d.cells))})
	return pos
}

// htmlTag is an inline tag the scanner recognized. style is the formatting it
// asks for the text it holds, 0 for a tag whose content keeps the style around
// it. raw marks an element whose content is kept as typed with the tags
// stripped (pre), drop one whose content is not read at all, void an empty
// element that takes no closing tag.
type htmlTag struct {
	name  string
	style Style
	raw   bool
	drop  bool
	void  bool
}

// htmlTags are the inline tags the preview renders. Anything else, block-level
// tags included, keeps its content and only disappears from the text itself.
var htmlTags = map[string]htmlTag{
	"b":        {name: "b", style: Bold},
	"strong":   {name: "strong", style: Bold},
	"i":        {name: "i", style: Italic},
	"em":       {name: "em", style: Italic},
	"cite":     {name: "cite", style: Italic},
	"var":      {name: "var", style: Italic},
	"dfn":      {name: "dfn", style: Italic},
	"s":        {name: "s", style: Strike},
	"del":      {name: "del", style: Strike},
	"strike":   {name: "strike", style: Strike},
	"code":     {name: "code", style: Mono},
	"kbd":      {name: "kbd", style: Mono},
	"samp":     {name: "samp", style: Mono},
	"tt":       {name: "tt", style: Mono},
	"br":       {name: "br", void: true},
	"hr":       {name: "hr", void: true},
	"img":      {name: "img", void: true},
	"wbr":      {name: "wbr", void: true},
	"pre":      {name: "pre", raw: true},
	"script":   {name: "script", drop: true},
	"style":    {name: "style", drop: true},
	"template": {name: "template", drop: true},
}

// htmlTagAt recognizes one tag starting at the less-than sign of s[i]: a name,
// optional attributes of printable runs, and a closing greater-than. It
// returns the tag and where scanning continues after it; end is 0 when s[i:]
// is not a tag, so a lone less-than stays the text it is.
func htmlTagAt(s string, i int) (htmlTag, int) {
	j := i + 1
	if j >= len(s) || !isAlpha(s[j]) {
		return htmlTag{}, 0
	}
	start := j
	for j < len(s) && isWord(s[j]) {
		j++
	}
	name := s[start:j]
	tag, known := htmlTags[name]
	if !known {
		// A mixed-case name matches the same tag: fold it, the one
		// allocation landing only where case folding is at all needed.
		if !isLowerASCII(name) {
			if folded, ok := htmlTags[lowerASCII(name)]; ok {
				tag, known = folded, true
				tag.name = folded.name
			}
		}
	}
	if !known {
		tag = htmlTag{name: lowerASCII(name)}
	}
	// The attributes and the tag's end: printable runs, quoted values, and
	// spaces, until a greater-than that closes the tag.
	for j < len(s) {
		switch c := s[j]; {
		case c == '>':
			return tag, j + 1
		case c == '"':
			end := strings.IndexByte(s[j+1:], '"')
			if end < 0 {
				return htmlTag{}, 0
			}
			j += end + 2
		case c == '\'':
			end := strings.IndexByte(s[j+1:], '\'')
			if end < 0 {
				return htmlTag{}, 0
			}
			j += end + 2
		case c == '/' && j+1 < len(s) && s[j+1] == '>':
			// A self-closing tag takes no content and no closing tag.
			if !known {
				tag.void = true
			} else {
				tag.void = true
			}
			return tag, j + 2
		case c == '<':
			return htmlTag{}, 0
		case c > ' ' && c < 0x7f || c >= 0x80:
			j++
		default:
			j++
		}
	}
	// The tag never closes: a message that is still arriving reads the rest
	// as the text it is.
	return htmlTag{}, 0
}

// contentEnd reports where the text a tag holds ends, and where scanning
// continues past its closing tag. Same-name openers nest: the content ends at
// the closer that matches the opening tag's depth, and a closer of another
// name does not end it. When the text holds no such closer the content runs
// to the end and scanning stops there: a message that is still arriving keeps
// the style the tag asked for. A closing tag without its greater-than is not
// a closing tag yet: the content stops at it and scanning continues right
// behind the half tag, so the text the line still holds after it shows as
// soon as it always would.
func (d *Document) contentEnd(s string, from int, name string) (content, next int) {
	depth := 1
	for j := from; j < len(s); {
		if s[j] != '<' {
			j++
			continue
		}
		if tag, end := htmlTagAt(s, j); end > 0 && tag.name == name && !tag.drop && !tag.void {
			// A same-name opener nests, raw ones included: its own closer
			// belongs to it.
			depth++
			j = end
			continue
		}
		start := d.closeTagStart(s, j, name)
		if start < 0 {
			return len(s), len(s)
		}
		if end := d.closeTagEnd(s, start, name); end >= 0 {
			depth--
			if depth == 0 {
				return start, end
			}
			j = end
			continue
		}
		// A half closing tag ends scanning behind itself: the content stops
		// at it and the text after it still shows.
		return start, start + 2 + len(name)
	}
	return len(s), len(s)
}

// closeTagStart reports where the element's closing tag starts at or after
// from, or -1 when the text holds none.
func (d *Document) closeTagStart(s string, from int, name string) int {
	open := "</" + name
	for j := from; j < len(s); {
		next := strings.IndexByte(s[j:], '<')
		if next < 0 {
			return -1
		}
		j += next
		// The name must end at the tag's boundary: a word character right
		// behind it means this is a different tag, like </bold for </b.
		if j+len(open) <= len(s) && strings.EqualFold(s[j:j+len(open)], open) {
			at := j + len(open)
			if at >= len(s) || !isWord(s[at]) {
				return j
			}
		}
		if !d.spend(1 + len(name)) {
			return -1
		}
		j++
	}
	return -1
}

// closeTagEnd reports where a closing tag that starts at s[start] ends, or -1
// when it never does.
func (d *Document) closeTagEnd(s string, start int, name string) int {
	end := strings.IndexByte(s[start:], '>')
	if end < 0 {
		return -1
	}
	d.spend(end)
	return start + end + 1
}

// lowerASCII folds the ASCII letters of s to lower case. It allocates only
// when s actually holds an upper-case letter.
func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if c := b[j]; c >= 'A' && c <= 'Z' {
					b[j] = c + ('a' - 'A')
				}
			}
			return string(b)
		}
	}
	return s
}

// isLowerASCII reports whether s holds no upper-case ASCII letter.
func isLowerASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			return false
		}
	}
	return true
}
