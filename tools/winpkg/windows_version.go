package winpkg

import (
	"debug/pe"
	"fmt"
)

// WindowsVersion is a Windows release as the loader numbers it: 6.2 is
// Windows 8 and Windows Server 2012, 6.3 is Windows 8.1 and Windows Server
// 2012 R2, and 10.0 is Windows 10, Windows 11 and Windows Server 2016 onward.
type WindowsVersion struct {
	Major, Minor uint16
}

// MinimumWindows is the oldest Windows any Viva program starts on: the Go
// runtime draws its random numbers from ProcessPrng, which Windows 7 and
// Windows Server 2008 R2 do not have, so the program would stop before it
// could log or show a message there.
var MinimumWindows = WindowsVersion{Major: 6, Minor: 2}

// Less reports whether v is an older release than other.
func (v WindowsVersion) Less(other WindowsVersion) bool {
	return v.Major < other.Major || v.Major == other.Major && v.Minor < other.Minor
}

func (v WindowsVersion) String() string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

// ProgramWindows reads the oldest Windows the program at path loads on: the
// subsystem version in its PE header, which the Windows loader compares with
// the running system before the program's first instruction. The Go linker
// writes it, and a newer Go can raise it.
func ProgramWindows(path string) (WindowsVersion, error) {
	file, err := pe.Open(path)
	if err != nil {
		return WindowsVersion{}, fmt.Errorf("winpkg: read the program's Windows version: %w", err)
	}
	defer file.Close()
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		return WindowsVersion{header.MajorSubsystemVersion, header.MinorSubsystemVersion}, nil
	case *pe.OptionalHeader32:
		return WindowsVersion{header.MajorSubsystemVersion, header.MinorSubsystemVersion}, nil
	}
	return WindowsVersion{}, fmt.Errorf("winpkg: %s has no PE optional header", path)
}

// windowsRequirement is the NSIS WinVer check and the release names for the
// oldest Windows the installer accepts: the program's own requirement, raised
// to MinimumWindows.
func windowsRequirement(program WindowsVersion) (check, english, chinese string) {
	switch {
	case !program.Less(WindowsVersion{Major: 10}):
		return "AtLeastWin10", "Windows 10 or Windows Server 2016", "Windows 10 或 Windows Server 2016"
	case !program.Less(WindowsVersion{Major: 6, Minor: 3}):
		return "AtLeastWin8.1", "Windows 8.1 or Windows Server 2012 R2", "Windows 8.1 或 Windows Server 2012 R2"
	}
	return "AtLeastWin8", "Windows 8 or Windows Server 2012", "Windows 8 或 Windows Server 2012"
}
