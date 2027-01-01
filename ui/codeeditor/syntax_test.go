package codeeditor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vivaui/viva/components"
)

// colored lists the colored pieces of each line with the name of their color.
func colored(language, source string) string {
	names := map[any]string{
		githubLight.comment: "comment", githubLight.keyword: "keyword", githubLight.text: "text",
		githubLight.constant: "constant", githubLight.entity: "entity", githubLight.variable: "variable",
	}
	syntax := NewSyntax(language, source, false)
	var out strings.Builder
	for i, line := range strings.Split(source, "\n") {
		for _, run := range syntax.Line(language, i, line, []components.CodeEditorRun{}) {
			fmt.Fprintf(&out, "%d %s %q\n", i, names[run.Color], line[run.Start:run.End])
		}
	}
	return out.String()
}

func TestSyntax(t *testing.T) {
	for _, test := range []struct{ language, source, want string }{
		{"typescript", "/**\n * 中文\n */\nexport interface Boats {\n  id?: number | null;\n}", `0 comment "/**"
1 comment " * 中文"
2 comment " */"
3 keyword "export"
3 keyword "interface"
3 entity "Boats"
4 variable "id"
4 keyword "?"
4 keyword ":"
4 constant "number"
4 keyword "|"
4 constant "null"
`},
		{"python", "# a\nclass Boat(BaseModel):\n    id: int = \"x # y\"", `0 comment "# a"
1 keyword "class"
1 entity "Boat"
2 constant "int"
2 keyword "="
2 text "\"x # y\""
`},
		{"rust", "pub struct Boat {\n    pub id: Option<i64>, // 1\n}", `0 keyword "pub"
0 keyword "struct"
0 entity "Boat"
1 keyword "pub"
1 entity "Option"
1 keyword "<"
1 keyword ">"
1 comment "// 1"
`},
		{"go", "Name string `json:\"name\"`\nx := 'unclosed\ny", "0 keyword \"string\"\n0 text \"`json:\\\"name\\\"`\"\n1 keyword \"=\"\n1 text \"'unclosed\"\n"},
		{"cobol", `MOVE "A" TO 1`, "0 text \"\\\"A\\\"\"\n0 constant \"1\"\n"},
	} {
		if got := colored(test.language, test.source); got != test.want {
			t.Errorf("%s:\n%s\nwant:\n%s", test.language, got, test.want)
		}
	}
}
