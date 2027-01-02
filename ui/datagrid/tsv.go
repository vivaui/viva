package datagrid

import "strings"

// FormatTSV serializes a block of cells as a spreadsheet does: columns split by
// tabs, rows by newlines, and a value holding a tab, a line break or a leading
// quote put in quotes with its own quotes doubled, so ParseTSV gives it back.
func FormatTSV(rows [][]string) string {
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		for j, value := range row {
			if j > 0 {
				b.WriteByte('\t')
			}
			if strings.ContainsAny(value, "\t\r\n") || strings.HasPrefix(value, `"`) {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(value, `"`, `""`))
				b.WriteByte('"')
			} else {
				b.WriteString(value)
			}
		}
	}
	return b.String()
}

// ParseTSV splits text a spreadsheet or a grid copied into its cells. Rows end
// at LF, CR or CRLF, and one line break at the end closes the last row instead
// of starting an empty one. A field that begins with a quote runs to its closing
// quote, so it can hold tabs and line breaks; text whose quotes never close is
// ordinary text and is split as it stands. The result has at least one cell.
func ParseTSV(text string) [][]string {
	if rows, ok := parseTSV(text, true); ok {
		return rows
	}
	rows, _ := parseTSV(text, false)
	return rows
}

func parseTSV(text string, quotes bool) (rows [][]string, ok bool) {
	var row []string
	start, closing := 0, -1
	quoted := false
	field := func(end int) {
		if closing >= start {
			row = append(row, strings.ReplaceAll(text[start+1:closing], `""`, `"`))
			return
		}
		row = append(row, text[start:end])
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quotes && i == start && c == '"' {
			quoted = true
			continue
		}
		if quoted {
			if c != '"' {
				continue
			}
			if i+1 < len(text) && text[i+1] == '"' {
				i++
			} else if i+1 == len(text) || strings.IndexByte("\t\r\n", text[i+1]) >= 0 {
				quoted, closing = false, i
			}
			continue
		}
		if c != '\t' && c != '\r' && c != '\n' {
			continue
		}
		field(i)
		if c != '\t' {
			rows, row = append(rows, row), nil
			if c == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
		}
		start, closing = i+1, -1
	}
	if quoted {
		return nil, false
	}
	if start < len(text) || len(row) > 0 || len(rows) == 0 {
		field(len(text))
		rows = append(rows, row)
	}
	return rows, true
}
