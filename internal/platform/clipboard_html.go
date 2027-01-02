package platform

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ClipboardHTMLText decodes the bytes another program put on the clipboard as
// HTML. They are UTF-8 by convention; a byte order mark says otherwise, which
// Firefox uses on Linux to hand over UTF-16. Invalid bytes are replaced, since
// markup that is mostly readable still pastes.
func ClipboardHTMLText(data []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	}
	text := ""
	if order != nil {
		data = data[2:]
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = order.Uint16(data[2*i:])
		}
		text = string(utf16.Decode(units))
	} else {
		text = string(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "\uFFFD")
		}
	}
	// A block is allocated in whole units, so text can end in padding.
	if end := strings.IndexByte(text, 0); end >= 0 {
		text = text[:end]
	}
	return text
}

// CFHTMLFragment is the copied fragment of a CF_HTML block: what its header's
// StartFragment and EndFragment name, or the whole document when a writer left
// them out or got them wrong. It returns "" for a block without a header.
func CFHTMLFragment(block []byte) string {
	// The header ends where the document starts, and ends at the latest at
	// the first tag.
	header := block
	if tag := bytes.IndexByte(header, '<'); tag >= 0 {
		header = header[:tag]
	}
	field := func(name string) int {
		_, value, ok := bytes.Cut(header, []byte(name+":"))
		if !ok {
			return -1
		}
		if end := bytes.IndexAny(value, "\r\n"); end >= 0 {
			value = value[:end]
		}
		n, err := strconv.Atoi(string(bytes.TrimSpace(value)))
		if err != nil {
			return -1
		}
		return n
	}
	for _, names := range [...][2]string{{"StartFragment", "EndFragment"}, {"StartHTML", "EndHTML"}} {
		start, end := field(names[0]), field(names[1])
		if start > 0 && start <= end && end <= len(block) {
			return ClipboardHTMLText(block[start:end])
		}
	}
	return ""
}
