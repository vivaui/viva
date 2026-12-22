package squashfs

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// image is a parsed SquashFS image: just enough of a reader to check what the
// writer produced, independent of the writer's own bookkeeping.
type image struct {
	data          []byte
	blockSize     int
	blockLog      uint16
	rootRef       uint64
	inodeTable    table
	dirTable      table
	entries       map[string]entry
	compressed    bool
	uncompressed  bool
	zlibBlocks    int
	rawBlocks     int
	metadataTimes []uint32
}

type table struct {
	stream []byte
	starts map[uint32]int
}

func (tb table) at(t *testing.T, block uint32, offset uint16, length int) []byte {
	t.Helper()
	start, ok := tb.starts[block]
	if !ok {
		t.Fatalf("metadata block %d is not a block start", block)
	}
	if start+int(offset)+length > len(tb.stream) {
		t.Fatalf("metadata read %d:%d+%d runs past the %d-byte stream", block, offset, length, len(tb.stream))
	}
	return tb.stream[start+int(offset) : start+int(offset)+length]
}

type entry struct {
	kind    uint16
	mode    uint32
	uid     uint16
	gid     uint16
	inode   uint32
	mtime   uint32
	data    []byte
	link    string
	entries []dirEntry
}

type dirEntry struct {
	name    string
	kind    uint16
	inumber uint32
	ref     uint64
}

func parse(t *testing.T, data []byte) *image {
	t.Helper()
	if len(data) < 96 || len(data)%4096 != 0 {
		t.Fatalf("image is %d bytes, not a padded filesystem", len(data))
	}
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(data[off:]) }
	u16 := func(off int) uint16 { return binary.LittleEndian.Uint16(data[off:]) }
	u64 := func(off int) uint64 { return binary.LittleEndian.Uint64(data[off:]) }
	if u32(0) != magic {
		t.Fatalf("magic = %#x", u32(0))
	}
	if u16(28) != major || u16(30) != minor {
		t.Fatalf("version %d.%d", u16(28), u16(30))
	}
	img := &image{
		data: data, blockSize: int(u32(12)), blockLog: u16(22), rootRef: u64(32),
		entries: map[string]entry{},
	}
	if img.blockSize == 0 || img.blockSize&(img.blockSize-1) != 0 {
		t.Fatalf("block size %d", img.blockSize)
	}
	if u32(16) != 0 {
		t.Fatalf("fragments = %d", u32(16))
	}
	if u16(20) != zlibComp {
		t.Fatalf("compression = %d", u16(20))
	}
	if u16(26) != 1 {
		t.Fatalf("no_ids = %d", u16(26))
	}
	if u64(56) != invalidBlock || u64(88) != invalidBlock {
		t.Fatalf("xattr or lookup table is present")
	}
	bytesUsed := u64(40)
	if bytesUsed > uint64(len(data)) || uint64(len(data))-bytesUsed >= 4096 {
		t.Fatalf("bytes_used = %d, file = %d", bytesUsed, len(data))
	}
	inodeStart, dirStart := u64(64), u64(72)
	fragStart := u64(80)
	if !(inodeStart >= 96 && dirStart >= inodeStart && fragStart >= dirStart && u64(48) >= fragStart) {
		t.Fatalf("table offsets inode %d dir %d fragment %d id %d", inodeStart, dirStart, fragStart, u64(48))
	}
	img.inodeTable = img.readTable(t, inodeStart, dirStart)
	img.dirTable = img.readTable(t, dirStart, fragStart)

	// The id table: index at id_table_start names one metadata block holding 0.
	idIndex := u64(48)
	if idIndex+8 > uint64(len(data)) {
		t.Fatal("id table index runs past the image")
	}
	idBlock := binary.LittleEndian.Uint64(data[idIndex:])
	ids := img.readMetadataBlock(t, idBlock)
	if len(ids) != 4 || binary.LittleEndian.Uint32(ids) != 0 {
		t.Fatalf("ids = %x", ids)
	}
	if idIndex+8 != bytesUsed {
		t.Fatalf("id table start %d, bytes_used = %d", idIndex, bytesUsed)
	}

	root, err := img.inode(t, img.rootRef)
	if err != nil {
		t.Fatal(err)
	}
	if root.kind != typeDirectory {
		t.Fatalf("root inode type %d", root.kind)
	}
	img.walk(t, "", root, 0)
	if len(img.entries) == 0 {
		t.Fatal("no entries were walked")
	}
	return img
}

func (img *image) readMetadataBlock(t *testing.T, offset uint64) []byte {
	t.Helper()
	if offset+2 > uint64(len(img.data)) {
		t.Fatalf("metadata block at %d runs past the image", offset)
	}
	header := binary.LittleEndian.Uint16(img.data[offset:])
	size := int(header &^ compressedBit)
	if size == 0 || size > metadataSize {
		t.Fatalf("metadata block at %d has size %d", offset, size)
	}
	if offset+2+uint64(size) > uint64(len(img.data)) {
		t.Fatalf("metadata block at %d is truncated", offset)
	}
	body := img.data[offset+2 : offset+2+uint64(size)]
	if len(body) > 0 && header&compressedBit != 0 {
		img.rawBlocks++
		return append([]byte(nil), body...)
	}
	img.zlibBlocks++
	reader, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("metadata block at %d: %v", offset, err)
	}
	uncompressed, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatalf("metadata block at %d: %v", offset, err)
	}
	if len(uncompressed) > metadataSize {
		t.Fatalf("metadata block at %d decompresses to %d bytes", offset, len(uncompressed))
	}
	return uncompressed
}

func (img *image) readTable(t *testing.T, start, end uint64) table {
	t.Helper()
	if end < start || end > uint64(len(img.data)) {
		t.Fatalf("table %d..%d outside the image", start, end)
	}
	result := table{starts: map[uint32]int{}}
	for offset := start; offset < end; {
		result.starts[uint32(offset-start)] = len(result.stream)
		block := img.readMetadataBlock(t, offset)
		result.stream = append(result.stream, block...)
		var header uint16
		header = binary.LittleEndian.Uint16(img.data[offset:])
		offset += 2 + uint64(header&^compressedBit)
	}
	return result
}

func (img *image) inode(t *testing.T, r uint64) (entry, error) {
	t.Helper()
	block := uint32(r >> 16)
	offset := uint16(r & 0xffff)
	header := img.inodeTable.at(t, block, offset, 16)
	var result entry
	result.kind = binary.LittleEndian.Uint16(header[0:])
	result.mode = uint32(binary.LittleEndian.Uint16(header[2:]))
	result.uid = binary.LittleEndian.Uint16(header[4:])
	result.gid = binary.LittleEndian.Uint16(header[6:])
	result.mtime = binary.LittleEndian.Uint32(header[8:])
	result.inode = binary.LittleEndian.Uint32(header[12:])
	img.metadataTimes = append(img.metadataTimes, result.mtime)
	switch result.kind {
	case typeDirectory:
		body := img.inodeTable.at(t, block, offset+16, 16)
		startBlock := binary.LittleEndian.Uint32(body[0:])
		fileSize := binary.LittleEndian.Uint16(body[8:])
		dirOffset := binary.LittleEndian.Uint16(body[10:])
		if fileSize < 3 {
			return result, io.ErrUnexpectedEOF
		}
		raw := img.dirTable.at(t, startBlock, dirOffset, int(fileSize)-3)
		result.entries = parseDir(t, raw)
	case typeFile:
		body := img.inodeTable.at(t, block, offset+16, 16)
		startBlock := binary.LittleEndian.Uint32(body[0:])
		fragment := binary.LittleEndian.Uint32(body[4:])
		if fragment != invalidFragment {
			t.Fatalf("file uses fragment %d", fragment)
		}
		fileSize := binary.LittleEndian.Uint32(body[12:])
		blocks := (int(fileSize) + img.blockSize - 1) / img.blockSize
		var sizes []uint32
		if blocks > 0 {
			list := img.inodeTable.at(t, block, offset+32, blocks*4)
			for i := 0; i < blocks; i++ {
				sizes = append(sizes, binary.LittleEndian.Uint32(list[i*4:]))
			}
		}
		var contents bytes.Buffer
		cursor := int(startBlock)
		for i, sizeField := range sizes {
			size := int(sizeField &^ compressedBitBlock)
			if cursor+size > len(img.data) {
				t.Fatalf("file block %d runs past the image", i)
			}
			body := img.data[cursor : cursor+size]
			cursor += size
			if sizeField&compressedBitBlock != 0 {
				img.uncompressed = true
				contents.Write(body)
				continue
			}
			img.compressed = true
			reader, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				t.Fatalf("file block %d: %v", i, err)
			}
			plain, err := io.ReadAll(reader)
			reader.Close()
			if err != nil {
				t.Fatalf("file block %d: %v", i, err)
			}
			if i < blocks-1 && len(plain) != img.blockSize {
				t.Fatalf("full block %d decompresses to %d bytes", i, len(plain))
			}
			contents.Write(plain)
		}
		if contents.Len() != int(fileSize) {
			t.Fatalf("file data is %d bytes, inode says %d", contents.Len(), fileSize)
		}
		result.data = contents.Bytes()
	case typeSymlink:
		body := img.inodeTable.at(t, block, offset+16, 8)
		size := binary.LittleEndian.Uint32(body[4:])
		target := img.inodeTable.at(t, block, offset+24, int(size))
		result.link = string(target)
	default:
		t.Fatalf("unexpected inode type %d", result.kind)
	}
	return result, nil
}

func parseDir(t *testing.T, data []byte) []dirEntry {
	t.Helper()
	var entries []dirEntry
	for offset := 0; offset < len(data); {
		if offset+12 > len(data) {
			t.Fatalf("directory header at %d runs past the directory", offset)
		}
		count := int(binary.LittleEndian.Uint32(data[offset:])) + 1
		startBlock := binary.LittleEndian.Uint32(data[offset+4:])
		inodeBase := binary.LittleEndian.Uint32(data[offset+8:])
		offset += 12
		for i := 0; i < count; i++ {
			if offset+8 > len(data) {
				t.Fatalf("directory entry at %d runs past the directory", offset)
			}
			entryOffset := binary.LittleEndian.Uint16(data[offset:])
			delta := int16(binary.LittleEndian.Uint16(data[offset+2:]))
			kind := binary.LittleEndian.Uint16(data[offset+4:])
			nameSize := int(binary.LittleEndian.Uint16(data[offset+6:])) + 1
			offset += 8
			if offset+nameSize > len(data) {
				t.Fatalf("directory name %q is truncated", data[offset:])
			}
			name := string(data[offset : offset+nameSize])
			offset += nameSize
			entries = append(entries, dirEntry{
				name: name, kind: kind, inumber: uint32(int64(inodeBase) + int64(delta)),
				ref: uint64(startBlock)<<16 | uint64(entryOffset),
			})
		}
	}
	return entries
}

func (img *image) walk(t *testing.T, dir string, parent entry, depth int) {
	t.Helper()
	if depth > 32 {
		t.Fatal("directory tree is too deep, probably a loop")
	}
	names := make([]string, 0, len(parent.entries))
	for _, child := range parent.entries {
		names = append(names, child.name)
	}
	if !sortedStrings(names) {
		t.Fatalf("%q: entries are not sorted: %v", dir, names)
	}
	for _, child := range parent.entries {
		full := child.name
		if dir != "" {
			full = dir + "/" + child.name
		}
		inode, err := img.inode(t, child.ref)
		if err != nil {
			t.Fatalf("%s: %v", full, err)
		}
		if inode.inode != child.inumber {
			t.Errorf("%s: entry names inode %d, inode says %d", full, child.inumber, inode.inode)
		}
		if inode.kind != child.kind {
			t.Errorf("%s: entry type %d, inode type %d", full, child.kind, inode.kind)
		}
		if inode.uid != 0 || inode.gid != 0 {
			t.Errorf("%s: uid/gid index %d/%d", full, inode.uid, inode.gid)
		}
		if _, duplicate := img.entries[full]; duplicate {
			t.Errorf("%s appears twice", full)
		}
		img.entries[full] = inode
		if inode.kind == typeDirectory {
			img.walk(t, full, inode, depth+1)
		}
	}
}

func sortedStrings(items []string) bool {
	for i := 1; i < len(items); i++ {
		if items[i-1] >= items[i] {
			return false
		}
	}
	return true
}

func TestWriteRoundTrip(t *testing.T) {
	random := make([]byte, 300*1024+123)
	rand.New(rand.NewSource(7)).Read(random) // does not compress: stored raw
	repeated := bytes.Repeat([]byte("repeated-text-"), 40000)
	modified := time.Unix(1700000000, 0).UTC()
	entries := []Entry{
		{Path: "usr/bin/tool", Mode: 0o755, Data: append([]byte("\x7fELF"), repeated...)},
		{Path: "usr/bin/random", Mode: 0o755, Data: random},
		{Path: "usr/bin/empty", Mode: 0o755},
		{Path: "usr/share/doc/readme.txt", Mode: 0o644, Data: []byte("hello\n")},
		{Path: "usr/share/empty", Dir: true},
		{Path: "usr/share/restricted", Dir: true, Mode: 0o700},
		{Path: "AppRun", Link: "usr/bin/tool"},
		{Path: "notes.txt", Mode: 0o600, Data: []byte("notes")},
	}
	var buffer bytes.Buffer
	if err := Write(&buffer, entries, Options{ModTime: modified, BlockSize: 131072}); err != nil {
		t.Fatal(err)
	}
	img := parse(t, buffer.Bytes())
	if img.blockSize != 131072 || img.blockLog != 17 {
		t.Errorf("block size %d log %d", img.blockSize, img.blockLog)
	}
	if !img.compressed || !img.uncompressed {
		t.Errorf("expected both compressed (%v) and uncompressed (%v) data blocks", img.compressed, img.uncompressed)
	}
	want := map[string]entry{
		"usr":                      {kind: typeDirectory, mode: 0o755},
		"usr/bin":                  {kind: typeDirectory, mode: 0o755},
		"usr/bin/tool":             {kind: typeFile, mode: 0o755, data: append([]byte("\x7fELF"), repeated...)},
		"usr/bin/random":           {kind: typeFile, mode: 0o755, data: random},
		"usr/bin/empty":            {kind: typeFile, mode: 0o755},
		"usr/share":                {kind: typeDirectory, mode: 0o755},
		"usr/share/doc":            {kind: typeDirectory, mode: 0o755},
		"usr/share/doc/readme.txt": {kind: typeFile, mode: 0o644, data: []byte("hello\n")},
		"usr/share/empty":          {kind: typeDirectory, mode: 0o755},
		"usr/share/restricted":     {kind: typeDirectory, mode: 0o700},
		"AppRun":                   {kind: typeSymlink, mode: 0o777, link: "usr/bin/tool"},
		"notes.txt":                {kind: typeFile, mode: 0o600, data: []byte("notes")},
	}
	if len(img.entries) != len(want) {
		t.Errorf("walked %d entries, want %d", len(img.entries), len(want))
	}
	for path, expected := range want {
		got, ok := img.entries[path]
		if !ok {
			t.Errorf("%s is missing", path)
			continue
		}
		if got.kind != expected.kind || got.mode != expected.mode || got.link != expected.link || !bytes.Equal(got.data, expected.data) {
			t.Errorf("%s = type %d mode %o link %q data %d bytes; want type %d mode %o link %q data %d bytes",
				path, got.kind, got.mode, got.link, len(got.data), expected.kind, expected.mode, expected.link, len(expected.data))
		}
		if got.mtime != uint32(modified.Unix()) {
			t.Errorf("%s mtime = %d", path, got.mtime)
		}
	}
}

func TestWriteRootOnly(t *testing.T) {
	var buffer bytes.Buffer
	if err := Write(&buffer, nil, Options{ModTime: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	if len(buffer.Bytes())%4096 != 0 {
		t.Fatalf("image is %d bytes", buffer.Len())
	}
	if err := Write(new(bytes.Buffer), nil, Options{ModTime: time.Unix(0, 0), BlockSize: 1000}); err == nil {
		t.Error("a block size that is not a power of two was accepted")
	}
	if err := Write(new(bytes.Buffer), nil, Options{ModTime: time.Unix(0, 0), BlockSize: 1 << 20}); err != nil {
		t.Errorf("1 MiB block size: %v", err)
	}
}

func TestWriteIsReproducibleAndOrderIndependent(t *testing.T) {
	modified := time.Unix(1700000000, 0)
	entries := []Entry{
		{Path: "usr/bin/a", Mode: 0o755, Data: bytes.Repeat([]byte("a"), 20000)},
		{Path: "usr/bin/b", Mode: 0o755, Data: []byte("b")},
		{Path: "etc/conf", Mode: 0o644, Data: []byte("x=y\n")},
	}
	reversed := []Entry{entries[2], entries[1], entries[0]}
	var first, second, third bytes.Buffer
	if err := Write(&first, entries, Options{ModTime: modified}); err != nil {
		t.Fatal(err)
	}
	if err := Write(&second, entries, Options{ModTime: modified}); err != nil {
		t.Fatal(err)
	}
	if err := Write(&third, reversed, Options{ModTime: modified}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Error("two writes of the same entries differ")
	}
	if !bytes.Equal(first.Bytes(), third.Bytes()) {
		t.Error("the input order changed the image")
	}
	// SOURCE_DATE_EPOCH / mtime changes the inode time and superblock time.
	var later bytes.Buffer
	if err := Write(&later, entries, Options{ModTime: modified.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first.Bytes(), later.Bytes()) {
		t.Error("a different modification time produced the same image")
	}
}

func TestWriteRejectsBadInput(t *testing.T) {
	modified := time.Unix(1700000000, 0)
	for _, test := range []struct {
		name    string
		entries []Entry
		options Options
		want    string
	}{
		{"absolute path", []Entry{{Path: "/usr/bin/a", Mode: 0o755}}, Options{ModTime: modified}, "relative"},
		{"parent path", []Entry{{Path: "usr/../a", Mode: 0o755}}, Options{ModTime: modified}, "relative"},
		{"trailing slash", []Entry{{Path: "usr/", Mode: 0o755}}, Options{ModTime: modified}, "relative"},
		{"double slash", []Entry{{Path: "usr//a", Mode: 0o755}}, Options{ModTime: modified}, "relative"},
		{"empty path", []Entry{{Path: "", Mode: 0o644}}, Options{ModTime: modified}, "relative"},
		{"duplicate", []Entry{{Path: "a", Mode: 0o644}, {Path: "a", Mode: 0o644}}, Options{ModTime: modified}, "more than once"},
		{"file as directory", []Entry{{Path: "a", Mode: 0o644}, {Path: "a/b", Mode: 0o644}}, Options{ModTime: modified}, "both a file and a directory"},
		{"directory as file", []Entry{{Path: "a", Dir: true}, {Path: "a", Mode: 0o644}}, Options{ModTime: modified}, "both a file and a directory"},
		{"duplicate directory", []Entry{{Path: "a/b", Mode: 0o644}, {Path: "a", Mode: 0o644}, {Path: "a", Dir: true}}, Options{ModTime: modified}, "both a file and a directory"},
		{"symlink directory", []Entry{{Path: "a", Link: "b", Dir: true}}, Options{ModTime: modified}, "both a directory and a symbolic link"},
		{"nul in link", []Entry{{Path: "a", Link: "b\x00c"}}, Options{ModTime: modified}, "NUL"},
		{"name too long", []Entry{{Path: strings.Repeat("a", 256), Mode: 0o644}}, Options{ModTime: modified}, "255"},
		{"old time", nil, Options{ModTime: time.Unix(-1, 0)}, "32 bits"},
		{"future time", nil, Options{ModTime: time.Unix(int64(1)<<33, 0)}, "32 bits"},
	} {
		err := Write(new(bytes.Buffer), test.entries, test.options)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want it to mention %q", test.name, err, test.want)
		}
	}
}
