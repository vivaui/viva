package capigen

import (
	"fmt"
	"strings"
)

// Header order is independent of opcode and struct declaration order.
const declarationHelpers = elementsHelpers +
	treeHelpers +
	controlsHelpers +
	scrollHelpers +
	eventsHelpers +
	paintHelpers +
	layoutHelpers +
	tableHelpers +
	measureHelpers

// renderDeclarationHelpers expands every {{init StructName field=expr, ...}}
// directive against the whitelist struct field order and rejects any raw C
// positional struct initializer left in the helper templates. Reordering fields
// in capi/internal/abi reorders the generated C initializers automatically, and
// adding or renaming a field fails validation instead of silently misaligning.
func renderDeclarationHelpers(structs []layoutStruct) (string, error) {
	byName := make(map[string]layoutStruct, len(structs))
	for _, s := range structs {
		byName[s.Name] = s
	}
	return expandHelperTemplate(declarationHelpers, byName)
}

func expandHelperTemplate(tmpl string, byName map[string]layoutStruct) (string, error) {
	var out strings.Builder
	out.Grow(len(tmpl))
	rest := tmpl
	for {
		idx := strings.Index(rest, "{{init ")
		if idx < 0 {
			if err := rejectRawStructInit(rest); err != nil {
				return "", err
			}
			out.WriteString(rest)
			break
		}
		prefix := rest[:idx]
		if err := rejectRawStructInit(prefix); err != nil {
			return "", err
		}
		out.WriteString(prefix)
		rest = rest[idx+len("{{init "):]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return "", fmt.Errorf("helper template has unterminated {{init")
		}
		body := strings.TrimSpace(rest[:end])
		rest = rest[end+2:]

		expanded, err := renderStructInitDirective(body, byName)
		if err != nil {
			return "", err
		}
		out.WriteString(expanded)
	}
	return out.String(), nil
}

func rejectRawStructInit(chunk string) error {
	if strings.Contains(chunk, "= {") || strings.Contains(chunk, "={") {
		return fmt.Errorf("helper template contains raw positional struct initializer; use {{init StructName field=expr, ...}}")
	}
	return nil
}

func renderStructInitDirective(body string, byName map[string]layoutStruct) (string, error) {
	sp := strings.IndexAny(body, " \t\n")
	if sp <= 0 {
		return "", fmt.Errorf("helper {{init}} directive missing fields: %q", body)
	}
	structName := body[:sp]
	s, ok := byName[structName]
	if !ok {
		return "", fmt.Errorf("helper {{init}} references unknown struct %q", structName)
	}
	provided := make(map[string]string, len(s.Fields))
	for _, item := range strings.Split(body[sp+1:], ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		name, expr, ok := strings.Cut(item, "=")
		name = strings.TrimSpace(name)
		expr = strings.TrimSpace(expr)
		if !ok || name == "" || expr == "" {
			return "", fmt.Errorf("helper {{init %s}} has invalid assignment %q", structName, item)
		}
		if _, dup := provided[name]; dup {
			return "", fmt.Errorf("helper {{init %s}} repeats field %q", structName, name)
		}
		provided[name] = expr
	}
	parts := make([]string, len(s.Fields))
	seen := make(map[string]bool, len(s.Fields))
	for i, f := range s.Fields {
		expr, ok := provided[f.Name]
		if !ok {
			return "", fmt.Errorf("helper {{init %s}} is missing field %q", structName, f.Name)
		}
		seen[f.Name] = true
		parts[i] = expr
	}
	for name := range provided {
		if !seen[name] {
			return "", fmt.Errorf("helper {{init %s}} names unknown field %q", structName, name)
		}
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}
