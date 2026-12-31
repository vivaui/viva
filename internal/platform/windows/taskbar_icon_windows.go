package windows

import (
	"os"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

var getWindowPropertyStore = shell.NewProc("SHGetPropertyStoreForWindow")
var iidPropertyStore = guid{0x886d8eeb, 0x8cf2, 0x4446, [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}
var appModelKey = guid{0x9f4c2855, 0x9f79, 0x4b39, [8]byte{0xa8, 0xd0, 0xe1, 0xd4, 0x2d, 0xe1, 0xd5, 0xf3}}

const (
	appModelRelaunchCommand uint32 = 2
	appModelRelaunchIcon    uint32 = 3
	appModelRelaunchName    uint32 = 4
	appModelID              uint32 = 5
)

type propertyKey struct {
	Format guid
	ID     uint32
}

// PROPVARIANT's union is 16 bytes on Win64, 8 on Win32. The string pointer is
// borrowed only for SetValue, which copies it; it must not be PropVariantClear'd.
type stringProperty struct {
	Kind     uint16
	Reserved [3]uint16
	Text     *uint16
	Tail     uintptr
}

func setStringProperty(store uintptr, id uint32, text string) error {
	encoded, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	key := propertyKey{Format: appModelKey, ID: id}
	value := stringProperty{Kind: 31 /* VT_LPWSTR */, Text: encoded}
	return hresult(comCall2(store, 6 /* SetValue */, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))))
}

// Explorer reads the taskbar group's icon and launch target from its shortcut
// or these properties. Publish relaunch metadata before the window AppID,
// which tells Explorer to refresh the button.
func (state *windowState) setTaskbarProperties(iconPath string) error {
	name := state.config.TaskbarRelaunchName
	if iconPath == "" && name == "" {
		return nil
	}
	id := platform.AppUserModelID(state.config.Class)
	if id == "" {
		return nil
	}
	var command string
	if name != "" {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		command = syscall.EscapeArg(executable)
	}
	var icon string
	if iconPath != "" {
		icon = iconPath + ",0"
	}
	var store uintptr
	status, _, _ := getWindowPropertyStore.Call(state.window, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if err := hresult(status); err != nil {
		return err
	}
	defer release(&store)
	for _, property := range []struct {
		id   uint32
		text string
	}{
		{appModelRelaunchCommand, command},
		{appModelRelaunchIcon, icon},
		{appModelRelaunchName, name},
		{appModelID, id},
	} {
		if property.text == "" {
			continue
		}
		if err := setStringProperty(store, property.id, property.text); err != nil {
			return err
		}
		state.taskbarPropertiesSet |= 1 << property.id
	}
	return nil // HWND property stores apply SetValue immediately; no Commit.
}

func (state *windowState) clearTaskbarProperties() {
	if state.taskbarPropertiesSet == 0 {
		return
	}
	var store uintptr
	status, _, _ := getWindowPropertyStore.Call(state.window, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if hresult(status) != nil {
		return
	}
	defer release(&store)
	for _, id := range [...]uint32{appModelRelaunchCommand, appModelRelaunchIcon, appModelRelaunchName, appModelID} {
		if state.taskbarPropertiesSet&(1<<id) == 0 {
			continue
		}
		key := propertyKey{Format: appModelKey, ID: id}
		var empty stringProperty // VT_EMPTY releases the window's stored value.
		comCall2(store, 6, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&empty)))
	}
	state.taskbarPropertiesSet = 0
}
