package codeeditor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// Syntax colors source code the way GitHub does: comments, texts, numbers, keywords and
// the names of types. It knows the common words of a language and not its grammar, which
// is enough to show a piece of code; an editor that has to be right brings a parser.
type Syntax struct{ lines [][]components.CodeEditorRun }

// NewSyntax reads source written in language: "csharp", "dart", "go", "java", "kotlin",
// "php", "python", "ruby", "rust", "swift" or "typescript". Of any other language it
// colors double quoted texts and numbers.
func NewSyntax(language, source string, dark bool) *Syntax {
	words, ok := languages[language]
	if !ok {
		words = syntaxWords{quotes: `"`}
	}
	palette := githubLight
	if dark {
		palette = githubDark
	}
	scanner := syntaxScanner{words: words, palette: palette, source: source, lines: [][]components.CodeEditorRun{nil}}
	scanner.scan()
	return &Syntax{lines: scanner.lines}
}

// Line is a components.CodeEditorSnapshot.HighlightLine of the source.
func (s *Syntax) Line(_ string, index int, _ string, dst []components.CodeEditorRun) []components.CodeEditorRun {
	if index < 0 || index >= len(s.lines) {
		return dst
	}
	return append(dst, s.lines[index]...)
}

type syntaxPalette struct {
	comment, keyword, text, constant, entity, variable gfx.Color
}

var (
	githubLight = syntaxPalette{
		comment: gfx.RGB(106, 115, 125), keyword: gfx.RGB(215, 58, 73), text: gfx.RGB(3, 47, 98),
		constant: gfx.RGB(0, 92, 197), entity: gfx.RGB(111, 66, 193), variable: gfx.RGB(227, 98, 9),
	}
	githubDark = syntaxPalette{
		comment: gfx.RGB(106, 115, 125), keyword: gfx.RGB(249, 117, 131), text: gfx.RGB(158, 203, 255),
		constant: gfx.RGB(121, 184, 255), entity: gfx.RGB(179, 146, 240), variable: gfx.RGB(255, 171, 112),
	}
)

// syntaxWords is what Syntax knows of a language. Words are separated by spaces.
type syntaxWords struct {
	line         string // starts a comment to the end of the line
	block        bool   // has /* */ comments
	quotes       string // that start and end a text
	keywords     string
	constants    string // values and built-in types that are shown as values
	declares     string // keywords that a new name follows
	capitalTypes bool   // a capitalized name is a type
	memberNames  bool   // a name before a colon at the start of a line is a member
}

const cLikeQuotes = `"'`

var languages = map[string]syntaxWords{
	"typescript": {
		line: "//", block: true, quotes: "\"'`", declares: "class interface type enum function",
		keywords:    "as async await break case catch class const continue default do else enum export extends finally for from function if implements import in instanceof interface let new of return switch this throw try type typeof var while",
		constants:   "string number boolean unknown any never void object null undefined true false",
		memberNames: true,
	},
	"python": {
		line: "#", quotes: cLikeQuotes, declares: "class def",
		keywords:  "and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield",
		constants: "str int float bool bytes dict list set tuple object None True False",
	},
	"go": {
		line: "//", block: true, quotes: "\"'`", declares: "type func",
		keywords:  "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var string int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 float32 float64 bool byte rune error any",
		constants: "true false nil",
	},
	"rust": {
		line: "//", block: true, quotes: `"`, declares: "struct enum fn trait type", capitalTypes: true,
		keywords:  "as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self static struct super trait type unsafe use where while",
		constants: "true false",
	},
	"kotlin": {
		line: "//", block: true, quotes: cLikeQuotes, declares: "class interface object fun", capitalTypes: true,
		keywords:  "as break class companion continue data do else for fun if import in interface is object override package private public return sealed super this throw try val var when while",
		constants: "true false null",
	},
	"swift": {
		line: "//", block: true, quotes: `"`, declares: "class struct enum protocol func", capitalTypes: true,
		keywords:  "as break case class continue default defer do else enum extension for func guard if import in init internal let private protocol public return self static struct switch throw try var where while",
		constants: "true false nil",
	},
	"dart": {
		line: "//", block: true, quotes: cLikeQuotes, declares: "class enum mixin", capitalTypes: true,
		keywords:  "abstract as async await break case class const continue default do else enum extends final for if implements import in is late mixin new required return static super switch this throw try var void while with",
		constants: "true false null",
	},
	"java": {
		line: "//", block: true, quotes: cLikeQuotes, declares: "class interface enum record", capitalTypes: true,
		keywords:  "abstract break case catch class continue default do else enum extends final finally for if implements import instanceof interface new package private protected public record return static super switch this throw throws try void while boolean byte char double float int long short",
		constants: "true false null",
	},
	"csharp": {
		line: "//", block: true, quotes: cLikeQuotes, declares: "class interface enum record struct", capitalTypes: true,
		keywords:  "abstract as async await base break case catch class const continue default do else enum finally for foreach if in interface internal is namespace new override private protected public readonly record return sealed static struct switch this throw try using var virtual void while bool byte char decimal double float int long object short string",
		constants: "true false null",
	},
	"php": {
		line: "//", block: true, quotes: cLikeQuotes, declares: "class interface trait function",
		keywords:  "abstract as break case catch class const continue default do echo else extends final finally for foreach function if implements interface namespace new private protected public return static switch throw trait try use while bool float int string mixed array void",
		constants: "true false null",
	},
	"ruby": {
		line: "#", quotes: cLikeQuotes, declares: "class module def",
		keywords:  "alias and begin break case class def defined do else elsif end ensure for if in module next not or redo rescue retry return self super then undef unless until when while yield attr_accessor attr_reader require",
		constants: "true false nil",
	},
}

type syntaxScanner struct {
	words    syntaxWords
	palette  syntaxPalette
	source   string
	lines    [][]components.CodeEditorRun
	at       int
	start    int // of the line at is in
	declared bool
}

func (s *syntaxScanner) scan() {
	for s.at < len(s.source) {
		rest := s.source[s.at:]
		r, size := utf8.DecodeRuneInString(rest)
		switch {
		case r == '\n':
			s.newLine()
		case s.words.line != "" && strings.HasPrefix(rest, s.words.line):
			s.color(endBefore(rest, "\n"), s.palette.comment)
		case s.words.block && strings.HasPrefix(rest, "/*"):
			s.color(endAfter(rest, 2, "*/"), s.palette.comment)
		case strings.HasPrefix(rest, `"""`) && strings.Contains(s.words.quotes, `"`):
			s.color(endAfter(rest, 3, `"""`), s.palette.text)
		case strings.ContainsRune(s.words.quotes, r):
			s.color(quoted(rest, byte(r)), s.palette.text)
		case isWordStart(r):
			s.word()
		case unicode.IsDigit(r):
			s.color(wordEnd(rest), s.palette.constant)
		case strings.ContainsRune("=|&?+-!<>", r) || r == ':' && s.words.memberNames || r == '*':
			s.color(size, s.palette.keyword)
		default:
			s.at += size
		}
	}
}

func (s *syntaxScanner) word() {
	rest := s.source[s.at:]
	size := wordEnd(rest)
	word := rest[:size]
	declared := s.declared
	s.declared = false
	switch {
	case declared:
		s.color(size, s.palette.entity)
	case s.words.memberNames && s.startsLine() && isMember(rest[size:]):
		s.color(size, s.palette.variable)
	case hasWord(s.words.keywords, word):
		s.declared = hasWord(s.words.declares, word)
		s.color(size, s.palette.keyword)
	case hasWord(s.words.constants, word):
		s.color(size, s.palette.constant)
	case s.words.capitalTypes && unicode.IsUpper([]rune(word)[0]):
		s.color(size, s.palette.entity)
	default:
		s.at += size
	}
}

// startsLine reports whether only blanks are before at on its line.
func (s *syntaxScanner) startsLine() bool { return strings.TrimSpace(s.source[s.start:s.at]) == "" }

func (s *syntaxScanner) newLine() {
	s.at++
	s.start = s.at
	s.lines = append(s.lines, nil)
}

// color gives the next size bytes a color, line by line.
func (s *syntaxScanner) color(size int, color gfx.Color) {
	for end := s.at + size; s.at < end; {
		stop := end
		if line := strings.IndexByte(s.source[s.at:end], '\n'); line >= 0 {
			stop = s.at + line
		}
		if stop > s.at {
			last := len(s.lines) - 1
			s.lines[last] = append(s.lines[last], components.CodeEditorRun{Start: s.at - s.start, End: stop - s.start, Color: color})
		}
		s.at = stop
		if s.at < end {
			s.newLine()
		}
	}
}

func isWordStart(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) }

func wordEnd(text string) int {
	if end := strings.IndexFunc(text, func(r rune) bool { return !isWordStart(r) && !unicode.IsDigit(r) }); end >= 0 {
		return end
	}
	return len(text)
}

// isMember reports whether a colon follows, as after the name of a member.
func isMember(after string) bool {
	after = strings.TrimPrefix(strings.TrimLeft(after, " \t"), "?")
	return strings.HasPrefix(after, ":")
}

func hasWord(words, word string) bool { return slices.Contains(strings.Fields(words), word) }

func endBefore(text, mark string) int {
	if at := strings.Index(text, mark); at >= 0 {
		return at
	}
	return len(text)
}

// endAfter is where what began with skip bytes ends with mark, or the end of text.
func endAfter(text string, skip int, mark string) int {
	if at := strings.Index(text[skip:], mark); at >= 0 {
		return skip + at + len(mark)
	}
	return len(text)
}

// quoted is the length of a text in quotes, which ends with its line if it is not closed.
// A text in back quotes can take several.
func quoted(text string, quote byte) int {
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		case '\n':
			if quote != '`' {
				return i
			}
		}
	}
	return len(text)
}
