package platform

import (
	"io"
	"mime"
	"strings"
	"unicode/utf8"
)

// CharsetDecoder converts raw bytes encoded in a legacy non-UTF-8 charset (such
// as GB18030, GBK, GB2312, or Big5) to UTF-8 using platform-native codecs so the
// application ships no extra encoding tables.
type CharsetDecoder func(raw []byte, charset string) (string, bool)

// DecodeDownloadFileName resolves the final cleaned file name from an HTTP
// Content-Disposition header (when the engine exposes one, such as macOS),
// falling back to plain cleaning of the engine's already-decoded suggested name
// and the download URL.
//
// Only real Content-Disposition headers are parsed for RFC 5987 filename*,
// RFC 2047 encoded words, percent-encoded non-ASCII names, and ISO-8859-1
// mojibake; engine-provided suggested names are never percent-decoded or
// re-encoded so names such as "100%25.txt" or "café.txt" stay intact.
func DecodeDownloadFileName(contentDisposition, suggested, address string, decode CharsetDecoder) string {
	if contentDisposition != "" {
		if fromHeader := parseContentDispositionFilename(contentDisposition, decode); fromHeader != "" {
			if cleaned := cleanDownloadName(fromHeader); cleaned != "" {
				return cleaned
			}
		}
	}
	return DownloadFileName(suggested, address)
}

func parseContentDispositionFilename(header string, decode CharsetDecoder) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	var extendedValue, plainValue string
	scanHeaderParams(header, func(part string) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			return
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case strings.EqualFold(key, "filename*"):
			if decoded := decodeRFC5987(unquoteHeaderValue(value), decode); decoded != "" {
				extendedValue = decoded
			}
		case strings.EqualFold(key, "filename"):
			if plainValue == "" {
				if decoded := decodeHeaderFilenameValue(unquoteHeaderValue(value), decode); decoded != "" {
					plainValue = decoded
				}
			}
		}
	})
	if extendedValue != "" {
		return extendedValue
	}
	return plainValue
}

func scanHeaderParams(header string, visit func(part string)) {
	start := 0
	inQuotes := false
	escaped := false
	for index := 0; index < len(header); index++ {
		ch := header[index]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if ch == ';' && !inQuotes {
			visit(header[start:index])
			start = index + 1
		}
	}
	visit(header[start:])
}

func unquoteHeaderValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		inner := value[1 : len(value)-1]
		if !strings.ContainsRune(inner, '\\') {
			return inner
		}
		var out strings.Builder
		out.Grow(len(inner))
		for index := 0; index < len(inner); index++ {
			if inner[index] == '\\' && index+1 < len(inner) {
				index++
			}
			out.WriteByte(inner[index])
		}
		return out.String()
	}
	return value
}

func decodeRFC5987(value string, decode CharsetDecoder) string {
	first := strings.IndexByte(value, '\'')
	if first < 0 {
		return ""
	}
	second := strings.IndexByte(value[first+1:], '\'')
	if second < 0 {
		return ""
	}
	charset := strings.TrimSpace(value[:first])
	encoded := value[first+1+second+1:]
	raw, _ := percentDecodeBytes(encoded)
	return decodeBytesWithCharset(raw, charset, decode)
}

func decodeHeaderFilenameValue(raw string, decode CharsetDecoder) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	value = repairLatin1Mojibake(value, decode)
	if strings.Contains(value, "=?") && strings.Contains(value, "?=") {
		decoder := mime.WordDecoder{
			CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
				return filenameCharsetReader(charset, input, decode)
			},
		}
		if decoded, err := decoder.DecodeHeader(value); err == nil && strings.TrimSpace(decoded) != "" {
			value = strings.TrimSpace(decoded)
		}
	}
	// Legacy servers sometimes percent-encode non-ASCII bytes in plain filename=.
	// Only decode when the percent escapes produce non-ASCII bytes, leaving
	// literal ASCII escapes such as "100%25.txt" untouched.
	if strings.ContainsRune(value, '%') {
		if decoded, changed := percentDecodeBytes(value); changed && hasHighBytes(decoded) {
			if candidate := decodeBytesAuto(decoded, decode); candidate != "" {
				value = candidate
			}
		}
	}
	return value
}

func repairLatin1Mojibake(value string, decode CharsetDecoder) string {
	hasHighByte := false
	for _, r := range value {
		if r > 0xFF {
			return value
		}
		if r >= 0x80 {
			hasHighByte = true
		}
	}
	if !hasHighByte {
		return value
	}
	raw := make([]byte, 0, len(value))
	for _, r := range value {
		raw = append(raw, byte(r))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Only attempt unlabelled GB18030 decoding when every non-ASCII byte pairs
	// cleanly with another high byte (>= 0x80), so legitimate Latin-1 names
	// like "résumé.pdf" or "café.txt" are never turned into CJK characters.
	if decode != nil && looksLikeHighByteCJKPairs(raw) {
		if decoded, ok := decode(raw, "gb18030"); ok && decoded != "" && !strings.ContainsRune(decoded, utf8.RuneError) {
			return decoded
		}
	}
	return value
}

func hasHighBytes(raw []byte) bool {
	for _, b := range raw {
		if b >= 0x80 {
			return true
		}
	}
	return false
}

// looksLikeHighByteCJKPairs reports whether every non-ASCII byte in raw is part
// of a valid two-byte 0x81..0xFE + 0x80..0xFE pair without consuming ASCII
// letters as trailing bytes.
func looksLikeHighByteCJKPairs(raw []byte) bool {
	pairs := 0
	for index := 0; index < len(raw); {
		b := raw[index]
		if b < 0x80 {
			index++
			continue
		}
		if b < 0x81 || b > 0xFE || index+1 >= len(raw) {
			return false
		}
		trail := raw[index+1]
		if trail < 0x80 || trail > 0xFE {
			return false
		}
		pairs++
		index += 2
	}
	return pairs > 0
}

func percentDecodeBytes(text string) ([]byte, bool) {
	if !strings.ContainsRune(text, '%') {
		return []byte(text), false
	}
	out := make([]byte, 0, len(text))
	changed := false
	for index := 0; index < len(text); index++ {
		if text[index] == '%' && index+2 < len(text) {
			high, low := hexValue(text[index+1]), hexValue(text[index+2])
			if high >= 0 && low >= 0 {
				out = append(out, byte(high<<4|low))
				index += 2
				changed = true
				continue
			}
		}
		out = append(out, text[index])
	}
	return out, changed
}

func decodeBytesAuto(raw []byte, decode CharsetDecoder) string {
	if len(raw) == 0 {
		return ""
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	if decode != nil && looksLikeHighByteCJKPairs(raw) {
		if decoded, ok := decode(raw, "gb18030"); ok && decoded != "" && !strings.ContainsRune(decoded, utf8.RuneError) {
			return decoded
		}
	}
	return ""
}

func decodeBytesWithCharset(raw []byte, charset string, decode CharsetDecoder) string {
	if len(raw) == 0 {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		if candidate := decodeBytesAuto(raw, decode); candidate != "" {
			return candidate
		}
		return string(raw)
	case "iso-8859-1", "latin1", "latin-1":
		return decodeLatin1(raw)
	default:
		if decode != nil {
			if decoded, ok := decode(raw, charset); ok && decoded != "" {
				return decoded
			}
		}
	}
	if candidate := decodeBytesAuto(raw, decode); candidate != "" {
		return candidate
	}
	return string(raw)
}

func decodeLatin1(raw []byte) string {
	var out strings.Builder
	out.Grow(len(raw))
	for _, b := range raw {
		out.WriteRune(rune(b))
	}
	return out.String()
}

func filenameCharsetReader(charset string, input io.Reader, decode CharsetDecoder) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	}
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(decodeBytesWithCharset(data, charset, decode)), nil
}
