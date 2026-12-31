package windows

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
	win "golang.org/x/sys/windows"
)

func withTaskbarTestWindow(t testing.TB, config platform.Config, run func(*windowState)) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	className, instance, unregister := registerSessionTestClass(t, "VivaTaskbarPropertyTest")
	defer unregister()
	application := &windowsApplication{className: className, instance: instance}
	state, hwnd := openHiddenTestWindow(t, application, className, instance, config)
	defer destroyWindow.Call(hwnd)
	state.window = hwnd
	run(state)
}

func readTaskbarProperty(t *testing.T, hwnd uintptr, id uint32) string {
	t.Helper()
	var store uintptr
	status, _, _ := getWindowPropertyStore.Call(hwnd, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if err := hresult(status); err != nil {
		t.Fatal(err)
	}
	defer release(&store)
	key := propertyKey{Format: appModelKey, ID: id}
	var value stringProperty
	if err := hresult(comCall2(store, 5 /* GetValue */, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))); err != nil {
		t.Fatal(err)
	}
	defer ole.NewProc("PropVariantClear").Call(uintptr(unsafe.Pointer(&value)))
	switch value.Kind {
	case 0: // VT_EMPTY
		return ""
	case 31: // VT_LPWSTR
		return utf16PtrToString(value.Text)
	default:
		t.Fatalf("unexpected type for property %d: %d", id, value.Kind)
		return ""
	}
}

func TestTaskbarRelaunchUsesTheExecutableWithoutStartupArguments(t *testing.T) {
	const name = "Viva 桌面"
	iconPath := filepath.Join(t.TempDir(), "taskbar icon.ico")
	withTaskbarTestWindow(t, platform.Config{Class: "Viva.TaskbarTest", TaskbarRelaunchName: name}, func(state *windowState) {
		// A window still supplies the relaunch pair when it has no custom icon.
		state.setIcons(platform.WindowIcon{})
		command := readTaskbarProperty(t, state.window, appModelRelaunchCommand)
		arguments, err := win.DecomposeCommandLine(command)
		if err != nil {
			t.Fatal(err)
		}
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		if len(arguments) != 1 || arguments[0] != executable {
			t.Fatalf("shell relaunch from %q resolves to %q, want only %q", command, arguments, executable)
		}
		if got := readTaskbarProperty(t, state.window, appModelRelaunchName); got != name {
			t.Fatalf("taskbar display name = %q, want %q", got, name)
		}

		if err := state.setTaskbarProperties(iconPath); err != nil {
			t.Fatal(err)
		}
		if got := readTaskbarProperty(t, state.window, appModelRelaunchCommand); got != command {
			t.Fatalf("updating the taskbar icon changed the relaunch command to %q", got)
		}
		if got := readTaskbarProperty(t, state.window, appModelRelaunchIcon); got != iconPath+",0" {
			t.Fatalf("taskbar icon source = %q, want icon at %q", got, iconPath)
		}

		state.clearTaskbarProperties()
		for _, id := range [...]uint32{appModelRelaunchCommand, appModelRelaunchIcon, appModelRelaunchName, appModelID} {
			if got := readTaskbarProperty(t, state.window, id); got != "" {
				t.Errorf("taskbar property %d survived cleanup: %q", id, got)
			}
		}
	})
}

func BenchmarkTaskbarRelaunchProperties(b *testing.B) {
	withTaskbarTestWindow(b, platform.Config{Class: "Viva.TaskbarTest", TaskbarRelaunchName: "Viva"}, func(state *windowState) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if err := state.setTaskbarProperties(""); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})
}
