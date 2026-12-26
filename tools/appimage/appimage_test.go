package appimage

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/tools/desktopentry"
	"github.com/vivaui/viva/tools/linuxicon"
	"github.com/vivaui/viva/tools/mimeinfo"
)

// testRuntime is the smallest 64-bit little-endian ELF the runtime check
// accepts: a header and one section header at the end of the file, with the
// ELF machine of arch.
func testRuntime(machine uint16) []byte {
	runtime := make([]byte, 128)
	copy(runtime, "\x7fELF")
	runtime[4] = 2                                 // ELFCLASS64
	runtime[5] = 1                                 // ELFDATA2LSB
	runtime[6] = 1                                 // EV_CURRENT
	binary.LittleEndian.PutUint16(runtime[16:], 3) // ET_DYN
	binary.LittleEndian.PutUint16(runtime[18:], machine)
	binary.LittleEndian.PutUint32(runtime[20:], 1)
	binary.LittleEndian.PutUint64(runtime[40:], 64) // e_shoff
	binary.LittleEndian.PutUint16(runtime[52:], 64) // e_ehsize
	binary.LittleEndian.PutUint16(runtime[58:], 64) // e_shentsize
	binary.LittleEndian.PutUint16(runtime[60:], 1)  // e_shnum
	return runtime
}

func sample() Spec {
	return Spec{
		Executable: "fixture-notes", Name: "Fixture Notes", Version: "2.0.1", Arch: "amd64",
		Comment: "Takes notes", Category: "Development", Keywords: []string{"notes", "text"},
		URLSchemes: []string{"notes"}, FileTypes: []mimeinfo.Type{{MIME: "application/x-fixture-notes-note", Name: "Notes document", Extensions: []string{"note"}}},
		Program: []byte("\x7fELFprogram"),
		Icons: []linuxicon.Rendition{
			{Pixels: 48, PNG: []byte("png-48")},
			{Pixels: 256, PNG: []byte("png-256")},
		},
		Modified: time.Unix(1700000000, 0).UTC(),
	}
}

func TestCheckRuntime(t *testing.T) {
	for _, test := range []struct {
		arch string
		size int
	}{
		{"amd64", 128},
		{"arm64", 128},
	} {
		machine := runtimeMachine[test.arch]
		size, err := CheckRuntime(testRuntime(machine), test.arch)
		if err != nil || size != int64(test.size) {
			t.Errorf("%s: offset %d, %v", test.arch, size, err)
		}
	}
	// A section that ends after the section table decides the offset too.
	runtime := testRuntime(62)
	runtime[64+24] = 64 // sh_offset = 64 (the section header itself)
	binary.LittleEndian.PutUint64(runtime[64+24:], 64)
	binary.LittleEndian.PutUint64(runtime[64+32:], 32)
	if size, err := CheckRuntime(runtime, "amd64"); err != nil || size != 128 {
		t.Errorf("offset %d, %v", size, err)
	}

	for _, test := range []struct {
		name    string
		runtime func() []byte
		arch    string
		want    string
	}{
		{"wrong arch", func() []byte { return testRuntime(183) }, "amd64", "ELF machine"},
		{"loong64", func() []byte { return testRuntime(62) }, "loong64", "no runtime"},
		{"not elf", func() []byte { return []byte("#!/bin/sh\n") }, "amd64", "not an ELF"},
		{"trailing bytes", func() []byte { return append(testRuntime(62), 1, 2, 3) }, "amd64", "after its ELF sections"},
		{"truncated", func() []byte { return testRuntime(62)[:120] }, "amd64", "past the file"},
		{"no sections", func() []byte {
			runtime := testRuntime(62)
			binary.LittleEndian.PutUint64(runtime[40:], 0)
			return runtime
		}, "amd64", "section header table"},
		{"32-bit", func() []byte {
			runtime := testRuntime(62)
			runtime[4] = 1
			return runtime
		}, "amd64", "64-bit"},
	} {
		_, err := CheckRuntime(test.runtime(), test.arch)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want it to mention %q", test.name, err, test.want)
		}
	}
}

func TestEntriesLayout(t *testing.T) {
	spec := sample()
	spec.Locales = desktopentry.Locales{"zh_CN": {Name: "笔记"}}
	entries, err := spec.Entries()
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]int{}
	for index, entry := range entries {
		if _, duplicate := byPath[entry.Path]; duplicate {
			t.Fatalf("%s appears twice", entry.Path)
		}
		byPath[entry.Path] = index
	}
	at := func(path string) int {
		t.Helper()
		index, ok := byPath[path]
		if !ok {
			t.Fatalf("%s is missing from %v", path, byPath)
		}
		return index
	}
	if entry := entries[at("AppRun")]; entry.Link != "usr/bin/fixture-notes" || entry.Data != nil {
		t.Errorf("AppRun = %+v", entry)
	}
	if entry := entries[at(".DirIcon")]; entry.Link != "fixture-notes.png" {
		t.Errorf(".DirIcon = %+v", entry)
	}
	if entry := entries[at("fixture-notes.png")]; !bytes.Equal(entry.Data, []byte("png-256")) || entry.Mode != 0o644 {
		t.Errorf("root icon = %+v", entry)
	}
	program := entries[at("usr/bin/fixture-notes")]
	if program.Mode != 0o755 || !bytes.Equal(program.Data, spec.Program) {
		t.Errorf("program = %+v", program)
	}
	for _, path := range []string{"usr/share/icons/hicolor/48x48/apps/fixture-notes.png", "usr/share/icons/hicolor/256x256/apps/fixture-notes.png", "usr/share/mime/packages/fixture-notes.xml"} {
		if entries[at(path)].Mode != 0o644 {
			t.Errorf("%s mode %o", path, entries[at(path)].Mode)
		}
	}
	rootDesktop := string(entries[at("fixture-notes.desktop")].Data)
	shareDesktop := string(entries[at("usr/share/applications/fixture-notes.desktop")].Data)
	if rootDesktop != shareDesktop {
		t.Error("the root and usr/share desktop entries differ")
	}
	for _, want := range []string{
		"Name=Fixture Notes\n", "Name[zh_CN]=笔记\n", "Comment=Takes notes\n", "Exec=fixture-notes %U\n", "Icon=fixture-notes\n",
		"Categories=Development;\n", "Keywords=notes;text;\n", "Terminal=false\n",
		"MimeType=application/x-fixture-notes-note;x-scheme-handler/notes;\n",
	} {
		if !strings.Contains(rootDesktop, want) {
			t.Errorf("the desktop entry lacks %q:\n%s", want, rootDesktop)
		}
	}
}

func TestEntriesWithoutFileTypes(t *testing.T) {
	spec := sample()
	spec.FileTypes = nil
	spec.URLSchemes = nil
	entries, err := spec.Entries()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Path, "mime/packages") {
			t.Errorf("unexpected %s", entry.Path)
		}
		if entry.Path == "fixture-notes.desktop" && !strings.Contains(string(entry.Data), "Exec=fixture-notes\n") {
			t.Errorf("desktop entry without field code:\n%s", entry.Data)
		}
	}
}

func TestWriteStartsWithRuntime(t *testing.T) {
	spec := sample()
	runtime := testRuntime(62)
	var buffer bytes.Buffer
	if err := spec.Write(&buffer, runtime); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	if !bytes.HasPrefix(data, runtime) {
		t.Fatal("the AppImage does not start with the runtime")
	}
	if got := data[len(runtime) : len(runtime)+4]; !bytes.Equal(got, []byte("hsqs")) {
		t.Errorf("the SquashFS magic sits at %x, want 68737168", got)
	}
	var second bytes.Buffer
	if err := spec.Write(&second, runtime); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, second.Bytes()) {
		t.Error("two writes of the same spec differ")
	}
}

func TestWriteRefusesBadSpecAndRuntime(t *testing.T) {
	runtime := testRuntime(62)
	spec := sample()
	if err := spec.Write(&bytes.Buffer{}, testRuntime(183)); err == nil || !strings.Contains(err.Error(), "ELF machine") {
		t.Errorf("arm64 runtime for amd64: %v", err)
	}
	noIcon := sample()
	noIcon.Icons = nil
	if err := noIcon.Write(&bytes.Buffer{}, runtime); err == nil || !strings.Contains(err.Error(), "icon") {
		t.Errorf("without an icon: %v", err)
	}
	loong := sample()
	loong.Arch = "loong64"
	if _, err := loong.FileName(); err == nil || !strings.Contains(err.Error(), "loong64") {
		t.Errorf("loong64: %v", err)
	}
	if name, err := sample().FileName(); err != nil || name != "fixture-notes-2.0.1-linux-amd64.AppImage" {
		t.Errorf("file name = %q, %v", name, err)
	}
	for _, bad := range []Spec{
		{Executable: "../x", Name: "N", Version: "1", Arch: "amd64", Program: []byte("x"), Icons: sample().Icons},
		{Executable: "app", Name: "", Version: "1", Arch: "amd64", Program: []byte("x"), Icons: sample().Icons},
		{Executable: "app", Name: "N", Version: "1 2", Arch: "amd64", Program: []byte("x"), Icons: sample().Icons},
		{Executable: "app", Name: "N", Version: "1", Arch: "amd64", Program: nil, Icons: sample().Icons},
	} {
		if _, err := bad.FileName(); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}
