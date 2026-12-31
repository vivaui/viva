// Package appimage writes AppImage type 2 bundles for Linux: an AppImage
// runtime ELF followed by a SquashFS filesystem holding the application, its
// menu entry, its icon and an AppRun link.
//
// The runtime is not part of this package. It is the prebuilt type 2 runtime
// from the AppImage project, one ELF per architecture, and the caller supplies
// its bytes (viva package --appimage-runtime FILE). The filesystem starts
// immediately after the runtime's ELF section table, which is where the runtime
// looks for it.
package appimage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/vivaui/viva/tools/desktopentry"
	"github.com/vivaui/viva/tools/linuxicon"
	"github.com/vivaui/viva/tools/mimeinfo"
	"github.com/vivaui/viva/tools/squashfs"
	"github.com/vivaui/viva/tools/tarball"
)

// Spec describes the application to bundle.
type Spec struct {
	// Executable is the program's file name; it also names the menu entry and
	// the icon.
	Executable string
	// Name is the display name in the menu.
	Name    string
	Version string
	// Arch is amd64 or arm64: the architectures the type 2 runtime exists for.
	Arch     string
	Comment  string
	Category string
	Keywords []string
	Locales  desktopentry.Locales
	// URLSchemes are the link schemes the application opens.
	URLSchemes []string
	// FileTypes are the document types the application opens.
	FileTypes []mimeinfo.Type
	// Program is the executable's bytes.
	Program []byte
	// Icons are the rendered PNG sizes of the application icon, smallest
	// first; at least one is required, and the largest becomes the root icon.
	Icons []linuxicon.Rendition
	// Extra are the files the program loads, such as a native library, with paths
	// relative to usr/lib/<Executable> in the image.
	Extra []tarball.File
	// Modified is the modification time of every entry in the image.
	Modified time.Time
}

var executablePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// FileName is the release file name: <executable>-<version>-linux-<arch>.AppImage.
func (spec Spec) FileName() (string, error) {
	if err := spec.check(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s-linux-%s.AppImage", spec.Executable, spec.Version, spec.Arch), nil
}

func (spec Spec) check() error {
	switch {
	case !executablePattern.MatchString(spec.Executable):
		return fmt.Errorf("appimage: %q is not a plain executable name", spec.Executable)
	case spec.Name == "":
		return errors.New("appimage: the application needs a display name")
	case spec.Version == "" || strings.ContainsAny(spec.Version, "/ \t\n"):
		return fmt.Errorf("appimage: %q is not a usable version", spec.Version)
	case spec.Arch != "amd64" && spec.Arch != "arm64":
		return fmt.Errorf("appimage: architecture %q must be amd64 or arm64 (the type 2 runtime has no loong64 build)", spec.Arch)
	case len(spec.Program) == 0:
		return errors.New("appimage: the program is empty")
	case len(spec.Icons) == 0:
		return errors.New("appimage: an AppImage needs an application icon ([app] icon)")
	}
	return nil
}

// runtimeMachine is the ELF e_machine value of the runtime for each
// architecture.
var runtimeMachine = map[string]uint16{"amd64": 62, "arm64": 183}

// CheckRuntime reads the runtime ELF and returns the offset of its end, where
// the SquashFS filesystem begins. It refuses a file that is not a 64-bit
// little-endian ELF for arch, has no section header table (the runtime finds
// the filesystem through it), or has bytes after its last section: the runtime
// computes the offset from the sections, so such a file would put the
// filesystem somewhere else.
func CheckRuntime(runtime []byte, arch string) (int64, error) {
	machine, ok := runtimeMachine[arch]
	if !ok {
		return 0, fmt.Errorf("appimage: no runtime for architecture %q", arch)
	}
	if len(runtime) < 64 || string(runtime[:4]) != "\x7fELF" {
		return 0, errors.New("appimage: the runtime is not an ELF file")
	}
	if runtime[4] != 2 || runtime[5] != 1 {
		return 0, errors.New("appimage: the runtime must be a 64-bit little-endian ELF")
	}
	if got := binary.LittleEndian.Uint16(runtime[18:]); got != machine {
		return 0, fmt.Errorf("appimage: the runtime is for ELF machine %d, not %s (%d)", got, arch, machine)
	}
	sectionOffset := binary.LittleEndian.Uint64(runtime[40:])
	sectionSize := binary.LittleEndian.Uint16(runtime[58:])
	sectionCount := binary.LittleEndian.Uint16(runtime[60:])
	if sectionOffset == 0 || sectionCount == 0 {
		return 0, errors.New("appimage: the runtime has no section header table")
	}
	if sectionSize != 64 {
		return 0, fmt.Errorf("appimage: the runtime's section header size is %d, not 64", sectionSize)
	}
	tableEnd := sectionOffset + uint64(sectionSize)*uint64(sectionCount)
	last := sectionOffset + uint64(sectionSize)*uint64(sectionCount-1)
	if last+64 > uint64(len(runtime)) || tableEnd > uint64(len(runtime)) || tableEnd < sectionOffset {
		return 0, errors.New("appimage: the runtime's section header table runs past the file")
	}
	lastSectionEnd := binary.LittleEndian.Uint64(runtime[last+24:]) + binary.LittleEndian.Uint64(runtime[last+32:])
	offset := max(tableEnd, lastSectionEnd)
	if offset != uint64(len(runtime)) {
		if offset > uint64(len(runtime)) {
			return 0, errors.New("appimage: the runtime's last section runs past the file")
		}
		return 0, fmt.Errorf("appimage: the runtime has %d bytes after its ELF sections", uint64(len(runtime))-offset)
	}
	return int64(offset), nil
}

// DesktopEntry is the menu entry inside the AppDir. It starts the program by
// name, like the tar.gz's entry; the AppRun link at the root carries the start
// through the AppImage runtime.
func (spec Spec) DesktopEntry() ([]byte, error) {
	if err := spec.check(); err != nil {
		return nil, err
	}
	entry := desktopentry.Entry{
		Name: spec.Name, Comment: spec.Comment, Exec: spec.Executable, Icon: spec.Executable,
		Categories: []string{spec.Category}, Keywords: spec.Keywords, Locales: spec.Locales, StartupWMClass: spec.Executable,
		URLSchemes: spec.URLSchemes, MimeTypes: mimeinfo.Types(spec.FileTypes),
	}
	return entry.Bytes()
}

// Entries is the AppDir layout as SquashFS entries: AppRun and .DirIcon links,
// the root menu entry and icon, the program under usr/bin, the menu entry,
// icons and MIME package under usr/share.
func (spec Spec) Entries() ([]squashfs.Entry, error) {
	if err := spec.check(); err != nil {
		return nil, err
	}
	desktop, err := spec.DesktopEntry()
	if err != nil {
		return nil, err
	}
	largest := spec.Icons[len(spec.Icons)-1]
	entries := []squashfs.Entry{
		{Path: "AppRun", Link: "usr/bin/" + spec.Executable},
		{Path: ".DirIcon", Link: spec.Executable + ".png"},
		{Path: spec.Executable + ".desktop", Mode: 0o644, Data: desktop},
		{Path: spec.Executable + ".png", Mode: 0o644, Data: largest.PNG},
		{Path: "usr/bin/" + spec.Executable, Mode: 0o755, Data: spec.Program},
		{Path: "usr/share/applications/" + spec.Executable + ".desktop", Mode: 0o644, Data: desktop},
	}
	for _, icon := range spec.Icons {
		if icon.Pixels <= 0 || len(icon.PNG) == 0 {
			return nil, fmt.Errorf("appimage: icon %d px has no image", icon.Pixels)
		}
		entries = append(entries, squashfs.Entry{
			Path: fmt.Sprintf("usr/share/icons/hicolor/%dx%d/apps/%s.png", icon.Pixels, icon.Pixels, spec.Executable),
			Mode: 0o644, Data: icon.PNG,
		})
	}
	for _, file := range spec.Extra {
		entries = append(entries, squashfs.Entry{Path: "usr/lib/" + spec.Executable + "/" + file.Path, Mode: uint32(file.Mode), Data: file.Data})
	}
	if len(spec.FileTypes) > 0 {
		types, err := mimeinfo.Package(spec.FileTypes)
		if err != nil {
			return nil, err
		}
		entries = append(entries, squashfs.Entry{
			Path: "usr/share/mime/packages/" + spec.Executable + ".xml", Mode: 0o644, Data: types,
		})
	}
	return entries, nil
}

// Write writes the AppImage: runtime followed by the SquashFS image at the
// offset CheckRuntime reports.
func (spec Spec) Write(output io.Writer, runtime []byte) error {
	if err := spec.check(); err != nil {
		return err
	}
	if _, err := CheckRuntime(runtime, spec.Arch); err != nil {
		return err
	}
	entries, err := spec.Entries()
	if err != nil {
		return err
	}
	if _, err := output.Write(runtime); err != nil {
		return err
	}
	return squashfs.Write(output, entries, squashfs.Options{ModTime: spec.Modified})
}
