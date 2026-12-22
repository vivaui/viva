// Package squashfs writes reproducible SquashFS 4.0 images: the read-only
// filesystem inside an AppImage.
//
// The writer covers what an application bundle holds (directories, regular
// files and symbolic links), stores every block with zlib compression unless
// storing it uncompressed is smaller, and has no fragments, extended
// attributes or export table. Every entry has uid and gid 0 and the same
// modification time, so the same entries always produce the same bytes.
package squashfs

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strings"
	"time"
)

const (
	// metadataSize is the largest uncompressed block of the inode and
	// directory tables.
	metadataSize = 8192
	// defaultBlockSize is the default data block size, 128 KiB.
	defaultBlockSize = 131072
	maxBlockSize     = 1048576

	magic    = 0x73717368 // "hsqs"
	major    = 4
	minor    = 0
	zlibComp = 1

	flagNoFragments = 1 << 4
	flagNoXattrs    = 1 << 9

	compressedBit      = 1 << 15
	compressedBitBlock = 1 << 24

	typeDirectory = 1
	typeFile      = 2
	typeSymlink   = 3

	invalidFragment = uint32(0xffffffff)
	invalidBlock    = uint64(0xffffffffffffffff)
)

// Entry is one file of the image.
type Entry struct {
	// Path is slash-separated and relative, such as usr/bin/app. Directories
	// above an entry are created implicitly with mode 0o755; an entry with Dir
	// set creates an empty directory, or gives one whose mode differs.
	Path string
	// Mode is the permission bits: 0o755 for a program or directory, 0o644
	// otherwise. Symbolic links are always 0o777.
	Mode uint32
	// Dir marks a directory rather than a regular file.
	Dir bool
	// Link is the symbolic link target; a non-empty Link makes the entry a
	// symbolic link and Data is ignored.
	Link string
	// Data is the regular file's contents.
	Data []byte
}

// Options controls the image's shared properties.
type Options struct {
	// ModTime is the modification time of every entry and of the filesystem.
	// SquashFS stores whole seconds; a time before 1970 or after 2106 is an
	// error.
	ModTime time.Time
	// BlockSize is the largest uncompressed data block. Zero means 128 KiB.
	// It must be a power of two between 4096 and 1 MiB.
	BlockSize int
}

// Write writes the SquashFS image to output.
func Write(output io.Writer, entries []Entry, options Options) error {
	if options.BlockSize == 0 {
		options.BlockSize = defaultBlockSize
	}
	if options.BlockSize < 4096 || options.BlockSize > maxBlockSize || options.BlockSize&(options.BlockSize-1) != 0 {
		return fmt.Errorf("squashfs: block size %d must be a power of two between 4096 and %d", options.BlockSize, maxBlockSize)
	}
	seconds := options.ModTime.Unix()
	if seconds < 0 || seconds > math.MaxUint32 {
		return fmt.Errorf("squashfs: modification time %s does not fit in 32 bits", options.ModTime)
	}
	modified := uint32(seconds)

	root, count, err := buildTree(entries)
	if err != nil {
		return err
	}

	image, err := buildImage(root, count, modified, options.BlockSize)
	if err != nil {
		return err
	}
	_, err = output.Write(image)
	return err
}

// node is one entry of the tree being written.
type node struct {
	name string
	path string
	dir  bool
	mode uint32
	data []byte
	link string

	children []*node
	parent   *node

	inodeNumber uint32
	inodeRef    ref
	startBlock  uint64 // absolute offset of the first data block
	blockList   []uint32
	dirRef      ref
	dirSize     uint32
}

func (n *node) isDir() bool     { return n.dir }
func (n *node) isSymlink() bool { return n.link != "" }
func (n *node) inodeType() uint16 {
	switch {
	case n.dir:
		return typeDirectory
	case n.isSymlink():
		return typeSymlink
	default:
		return typeFile
	}
}

func buildTree(entries []Entry) (*node, uint32, error) {
	root := &node{name: "", dir: true, mode: 0o755}
	byPath := map[string]*node{"": root}
	// Create every directory above an entry first, then the entries in sorted
	// path order so nothing depends on the order of the input.
	var needDir func(string) (*node, error)
	needDir = func(full string) (*node, error) {
		if existing, ok := byPath[full]; ok {
			if !existing.dir {
				return nil, fmt.Errorf("squashfs: %q is both a file and a directory", full)
			}
			return existing, nil
		}
		parentPath, name := path.Split(full)
		parentPath = strings.TrimSuffix(parentPath, "/")
		parent, err := needDir(parentPath)
		if err != nil {
			return nil, err
		}
		dir := &node{name: name, path: full, dir: true, mode: 0o755, parent: parent}
		parent.children = append(parent.children, dir)
		byPath[full] = dir
		return dir, nil
	}
	ordered := append([]Entry(nil), entries...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	for _, entry := range ordered {
		if err := checkPath(entry.Path); err != nil {
			return nil, 0, err
		}
		parentPath, name := path.Split(entry.Path)
		parentPath = strings.TrimSuffix(parentPath, "/")
		parent, err := needDir(parentPath)
		if err != nil {
			return nil, 0, err
		}
		if entry.Link != "" && entry.Dir {
			return nil, 0, fmt.Errorf("squashfs: %q cannot be both a directory and a symbolic link", entry.Path)
		}
		switch {
		case entry.Dir:
			existing, ok := byPath[entry.Path]
			if !ok {
				dir := &node{name: name, path: entry.Path, dir: true, mode: 0o755, parent: parent}
				parent.children = append(parent.children, dir)
				byPath[entry.Path] = dir
				existing = dir
			} else if !existing.dir {
				return nil, 0, fmt.Errorf("squashfs: %q is both a file and a directory", entry.Path)
			}
			if existing != root {
				existing.mode = permissionBits(entry.Mode, 0o755)
			}
		default:
			if existing, exists := byPath[entry.Path]; exists {
				if existing.dir {
					return nil, 0, fmt.Errorf("squashfs: %q is both a file and a directory", entry.Path)
				}
				return nil, 0, fmt.Errorf("squashfs: %q appears more than once", entry.Path)
			}
			if len(entry.Data) > math.MaxUint32 || len(entry.Link) > math.MaxUint16 {
				return nil, 0, fmt.Errorf("squashfs: %q is too large", entry.Path)
			}
			if strings.ContainsAny(entry.Link, "\x00") {
				return nil, 0, fmt.Errorf("squashfs: the link %q has a NUL in its target", entry.Path)
			}
			item := &node{name: name, path: entry.Path, parent: parent, data: entry.Data, link: entry.Link}
			if item.isSymlink() {
				item.mode = 0o777
			} else {
				item.mode = permissionBits(entry.Mode, 0o644)
			}
			parent.children = append(parent.children, item)
			byPath[entry.Path] = item
		}
	}
	var assign func(*node)
	next := uint32(1)
	assign = func(item *node) {
		item.inodeNumber = next
		next++
		sort.Slice(item.children, func(i, j int) bool { return item.children[i].name < item.children[j].name })
		for _, child := range item.children {
			assign(child)
		}
	}
	assign(root)
	return root, next - 1, nil
}

// permissionBits keeps the permission bits of mode, or fallback when mode is
// zero. Directories may carry the set-user-ID and sticky bits too.
func permissionBits(mode, fallback uint32) uint32 {
	if mode == 0 {
		return fallback
	}
	return mode & 0o7777
}

func checkPath(name string) error {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || path.Clean(name) != name || strings.HasPrefix(name, "../") || name == ".." || strings.ContainsRune(name, 0) {
		return fmt.Errorf("squashfs: %q is not a relative, clean path", name)
	}
	if len(path.Base(name)) > 255 {
		return fmt.Errorf("squashfs: %q has a name longer than 255 bytes", name)
	}
	return nil
}

// ref is a reference to a byte in a metadata table: the offset of the
// metadata block within the table's compressed bytes, and the offset within
// that block once it is decompressed.
type ref struct {
	block  uint32
	offset uint16
}

func (r ref) value() uint64 { return uint64(r.block)<<16 | uint64(r.offset) }

// metadata packs structures into 8 KiB blocks, each stored compressed with its
// two-byte size header. The compressed byte offset of the block being filled
// does not change as it fills, so a reference can be taken before the block is
// complete.
type metadata struct {
	table   bytes.Buffer
	pending []byte
}

func (m *metadata) add(data []byte) (ref, error) {
	m.flushFull()
	if m.table.Len() > math.MaxUint32 {
		return ref{}, errors.New("squashfs: metadata table is too large")
	}
	if len(m.pending) > metadataSize-1 {
		return ref{}, errors.New("squashfs: metadata offset overflow")
	}
	r := ref{block: uint32(m.table.Len()), offset: uint16(len(m.pending))}
	m.pending = append(m.pending, data...)
	return r, nil
}

func (m *metadata) flushFull() {
	for len(m.pending) >= metadataSize {
		m.writeBlock(m.pending[:metadataSize])
		m.pending = m.pending[metadataSize:]
	}
}

func (m *metadata) finish() {
	m.flushFull()
	if len(m.pending) > 0 {
		m.writeBlock(m.pending)
		m.pending = nil
	}
}

func (m *metadata) writeBlock(block []byte) {
	stored, sizeField := storeBlock(block, compressedBit)
	var header [2]byte
	binary.LittleEndian.PutUint16(header[:], uint16(sizeField))
	m.table.Write(header[:])
	m.table.Write(stored)
}

// storeBlock compresses block and marks it uncompressed when compression does
// not make it smaller. flag is compressedBit for metadata blocks, or
// compressedBitBlock for data blocks; the returned size field is the stored
// length with flag set when the block is stored as it is.
func storeBlock(block []byte, flag uint32) (stored []byte, sizeField uint32) {
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err == nil {
		_, err = writer.Write(block)
	}
	if err == nil {
		err = writer.Close()
	}
	if err == nil && compressed.Len() < len(block) {
		return compressed.Bytes(), uint32(compressed.Len())
	}
	return block, uint32(len(block)) | flag
}

// buildImage lays out the filesystem: superblock, file data, inode table,
// directory table, and the id table, in that order.
func buildImage(root *node, inodeCount uint32, modified uint32, blockSize int) ([]byte, error) {
	blockLog := uint16(0)
	for size := blockSize; size > 1; size >>= 1 {
		blockLog++
	}

	// File data begins right after the 96-byte superblock.
	data := &bytes.Buffer{}
	start := uint64(96)
	var placeData func(*node) error
	placeData = func(item *node) error {
		if item.dir {
			for _, child := range item.children {
				if err := placeData(child); err != nil {
					return err
				}
			}
			return nil
		}
		if !item.isSymlink() && len(item.data) > 0 {
			if start > math.MaxUint32 {
				return fmt.Errorf("squashfs: %q starts past the 4 GiB limit of a basic file inode", item.path)
			}
			item.startBlock = start
			for offset := 0; offset < len(item.data); offset += blockSize {
				end := min(offset+blockSize, len(item.data))
				stored, sizeField := storeBlock(item.data[offset:end], compressedBitBlock)
				item.blockList = append(item.blockList, sizeField)
				data.Write(stored)
			}
			start = 96 + uint64(data.Len())
		}
		return nil
	}
	if err := placeData(root); err != nil {
		return nil, err
	}

	inodes := &metadata{}
	directories := &metadata{}
	var writeNode func(*node) error
	writeNode = func(item *node) error {
		for _, child := range item.children {
			if err := writeNode(child); err != nil {
				return err
			}
		}
		if item.dir {
			entries, err := directoryEntries(item)
			if err != nil {
				return err
			}
			dirRef, err := directories.add(entries)
			if err != nil {
				return err
			}
			item.dirRef = dirRef
			item.dirSize = uint32(len(entries)) + 3
			if item.dirSize > math.MaxUint16 {
				return fmt.Errorf("squashfs: directory %q is too large", item.path)
			}
		}
		inode, err := inodes.add(encodeInode(item, modified))
		if err != nil {
			return err
		}
		item.inodeRef = inode
		return nil
	}
	if err := writeNode(root); err != nil {
		return nil, err
	}
	inodes.finish()
	directories.finish()

	// id table: one metadata block holding the 32-bit Unix id 0, followed by
	// the index listing that block's absolute offset.
	inodeTableStart := uint64(96) + uint64(data.Len())
	directoryTableStart := inodeTableStart + uint64(inodes.table.Len())
	fragmentTableStart := directoryTableStart + uint64(directories.table.Len())
	idBlockStart := fragmentTableStart
	idBlock := &metadata{}
	idBlock.writeBlock(make([]byte, 4))
	idTableStart := idBlockStart + uint64(idBlock.table.Len())
	bytesUsed := idTableStart + 8

	if bytesUsed > math.MaxInt64/2 {
		return nil, errors.New("squashfs: image is too large")
	}
	var ids bytes.Buffer
	ids.Write(idBlock.table.Bytes())
	var index [8]byte
	binary.LittleEndian.PutUint64(index[:], idBlockStart)
	ids.Write(index[:])

	var super [96]byte
	put := func(offset int, value any) {
		switch v := value.(type) {
		case uint16:
			binary.LittleEndian.PutUint16(super[offset:], v)
		case uint32:
			binary.LittleEndian.PutUint32(super[offset:], v)
		case uint64:
			binary.LittleEndian.PutUint64(super[offset:], v)
		}
	}
	put(0, uint32(magic))
	put(4, inodeCount)
	put(8, modified)
	put(12, uint32(blockSize))
	put(16, uint32(0)) // fragments
	put(20, uint16(zlibComp))
	put(22, blockLog)
	put(24, uint16(flagNoFragments|flagNoXattrs))
	put(26, uint16(1)) // ids: one entry, uid and gid 0
	put(28, uint16(major))
	put(30, uint16(minor))
	put(32, root.inodeRef.value())
	put(40, bytesUsed)
	put(48, idTableStart)
	put(56, invalidBlock) // xattr id table
	put(64, inodeTableStart)
	put(72, directoryTableStart)
	put(80, fragmentTableStart)
	put(88, invalidBlock) // lookup (export) table

	image := bytes.NewBuffer(make([]byte, 0, 96+data.Len()+inodes.table.Len()+directories.table.Len()+ids.Len()+4096))
	image.Write(super[:])
	image.Write(data.Bytes())
	image.Write(inodes.table.Bytes())
	image.Write(directories.table.Bytes())
	image.Write(ids.Bytes())
	// mksquashfs pads the image to a 4 KiB boundary without counting the
	// padding in bytes_used; the runtime and mount tools expect the same.
	if tail := image.Len() & 4095; tail != 0 {
		image.Write(make([]byte, 4096-tail))
	}
	return image.Bytes(), nil
}

// directoryEntries encodes a directory's sorted entries into squashfs
// directory headers and entries. A new header starts whenever the entry count
// reaches 256, the child inode sits in another inode metadata block, or the
// child inode number does not fit the signed 16-bit delta.
func directoryEntries(dir *node) ([]byte, error) {
	var out bytes.Buffer
	var headers []int
	var count int
	var headerBlock uint32
	var headerInode uint32
	for _, child := range dir.children {
		if len(child.name) == 0 || len(child.name) > 255 {
			return nil, fmt.Errorf("squashfs: %q has an unusable name length", child.path)
		}
		block := child.inodeRef.block
		needHeader := count == 0 || count == 256 || block != headerBlock ||
			int64(child.inodeNumber)-int64(headerInode) > math.MaxInt16 || int64(child.inodeNumber)-int64(headerInode) < math.MinInt16
		if needHeader {
			headers = append(headers, out.Len())
			var header [12]byte
			binary.LittleEndian.PutUint32(header[4:], block)
			binary.LittleEndian.PutUint32(header[8:], child.inodeNumber)
			out.Write(header[:])
			headerBlock, headerInode, count = block, child.inodeNumber, 0
		}
		var entry [8]byte
		binary.LittleEndian.PutUint16(entry[0:], uint16(child.inodeRef.offset))
		binary.LittleEndian.PutUint16(entry[2:], uint16(int16(int64(child.inodeNumber)-int64(headerInode))))
		binary.LittleEndian.PutUint16(entry[4:], child.inodeType())
		binary.LittleEndian.PutUint16(entry[6:], uint16(len(child.name)-1))
		out.Write(entry[:])
		out.WriteString(child.name)
		count++
		data := out.Bytes()
		binary.LittleEndian.PutUint32(data[headers[len(headers)-1]:], uint32(count-1))
	}
	return out.Bytes(), nil
}

func encodeInode(item *node, modified uint32) []byte {
	var out bytes.Buffer
	writeBase := func() {
		var base [16]byte
		binary.LittleEndian.PutUint16(base[0:], item.inodeType())
		binary.LittleEndian.PutUint16(base[2:], uint16(item.mode&0o7777))
		binary.LittleEndian.PutUint16(base[4:], 0) // uid index
		binary.LittleEndian.PutUint16(base[6:], 0) // gid index
		binary.LittleEndian.PutUint32(base[8:], modified)
		binary.LittleEndian.PutUint32(base[12:], item.inodeNumber)
		out.Write(base[:])
	}
	writeBase()
	switch {
	case item.dir:
		subdirectories := uint32(0)
		for _, child := range item.children {
			if child.dir {
				subdirectories++
			}
		}
		var header [16]byte
		binary.LittleEndian.PutUint32(header[0:], item.dirRef.block)
		binary.LittleEndian.PutUint32(header[4:], subdirectories+2)
		binary.LittleEndian.PutUint16(header[8:], uint16(item.dirSize))
		binary.LittleEndian.PutUint16(header[10:], item.dirRef.offset)
		parent := uint32(1)
		if item.parent != nil {
			parent = item.parent.inodeNumber
		}
		binary.LittleEndian.PutUint32(header[12:], parent)
		out.Write(header[:])
	case item.isSymlink():
		var header [8]byte
		binary.LittleEndian.PutUint32(header[0:], 1)
		binary.LittleEndian.PutUint32(header[4:], uint32(len(item.link)))
		out.Write(header[:])
		out.WriteString(item.link)
	default:
		var header [16]byte
		binary.LittleEndian.PutUint32(header[0:], uint32(item.startBlock))
		binary.LittleEndian.PutUint32(header[4:], invalidFragment)
		binary.LittleEndian.PutUint32(header[8:], 0)
		binary.LittleEndian.PutUint32(header[12:], uint32(len(item.data)))
		out.Write(header[:])
		for _, size := range item.blockList {
			var block [4]byte
			binary.LittleEndian.PutUint32(block[:], size)
			out.Write(block[:])
		}
	}
	return out.Bytes()
}
