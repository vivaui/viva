package windows

import (
	"sync"
	"unsafe"
)

type windowsRelease struct {
	major, minor, build uint32
}

var rtlGetVersion = systemDLL("ntdll.dll").NewProc("RtlGetVersion")

// RtlGetVersion reports the actual OS version, independent of the app manifest.
var nativeWindowsRelease = sync.OnceValue(func() windowsRelease {
	var version struct {
		Size, Major, Minor, Build, Platform           uint32
		ServicePack                                   [128]uint16
		ServicePackMajor, ServicePackMinor, SuiteMask uint16
		ProductType, Reserved                         byte
	}
	version.Size = uint32(unsafe.Sizeof(version))
	if rtlGetVersion.Find() != nil {
		return windowsRelease{}
	}
	status, _, _ := rtlGetVersion.Call(uintptr(unsafe.Pointer(&version)))
	if status != 0 {
		return windowsRelease{}
	}
	return windowsRelease{major: version.Major, minor: version.Minor, build: version.Build}
})

func (version windowsRelease) supportsColorFonts() bool {
	return version.major > 6 || version.major == 6 && version.minor >= 3
}

// windowsBuild returns the build number on Windows 10 and later.
func windowsBuild() uint32 {
	version := nativeWindowsRelease()
	if version.major < 10 {
		return 0
	}
	return version.build
}
