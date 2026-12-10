package windows

import (
	"os"
	"reflect"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

type jumpTestObject struct{ table *[12]uintptr }

// COM keeps raw addresses across callbacks. Keep the fake on the heap so a
// callback that grows the Go stack cannot leave the native vtable pointer stale.
//
//go:noinline
func newJumpTestObject(table *[12]uintptr) *jumpTestObject {
	return &jumpTestObject{table: table}
}

func TestDesktopJumpTaskTitlePropertyUsesTheNativeVariantLayout(t *testing.T) {
	wantSize := uintptr(16)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		wantSize = 24
	}
	if size := unsafe.Sizeof(stringProperty{}); size != wantSize {
		t.Fatalf("PROPVARIANT size=%d want=%d", size, wantSize)
	}
	var linkTable, storeTable [12]uintptr
	store := newJumpTestObject(&storeTable)
	link := newJumpTestObject(&linkTable)
	committed, released := 0, 0
	storeTable[2] = syscall.NewCallback(func(this uintptr) uintptr { released++; return 0 })
	storeTable[6] = syscall.NewCallback(func(this, key, value uintptr) uintptr {
		runtime.GC()
		property := (*propertyKey)(pointer(key))
		variant := (*stringProperty)(pointer(value))
		if property.ID != 2 || property.Format.Data1 != 0xf29f85e0 || variant.Kind != 31 || utf16PtrToString(variant.Text) != "新窗口" {
			t.Error("task title was not a live native PKEY_Title/VT_LPWSTR")
		}
		return 0
	})
	storeTable[7] = syscall.NewCallback(func(this uintptr) uintptr { committed++; return 0 })
	linkTable[0] = syscall.NewCallback(func(this, iid, result uintptr) uintptr {
		*(*uintptr)(pointer(result)) = uintptr(unsafe.Pointer(store))
		return 0
	})
	if err := setJumpTaskTitle(uintptr(unsafe.Pointer(link)), "新窗口"); err != nil {
		t.Fatal(err)
	}
	if committed != 1 || released != 1 {
		t.Fatalf("property commits=%d releases=%d", committed, released)
	}
	runtime.KeepAlive(linkTable)
	runtime.KeepAlive(storeTable)
	runtime.KeepAlive(store)
	runtime.KeepAlive(link)
}

func TestDesktopJumpListCommitsKnownRecentAndNeverReinsertsRemovedFiles(t *testing.T) {
	for _, failure := range []int{-1, 3, 4, 6, 7, 8} {
		t.Run(string(rune('A'+failure+1)), func(t *testing.T) {
			var calls []int
			var table, removedTable [12]uintptr
			removed := newJumpTestObject(&removedTable)
			released := 0
			removedTable[2] = syscall.NewCallback(func(this uintptr) uintptr { released++; return 0 })
			object := newJumpTestObject(&table)
			table[3] = syscall.NewCallback(func(this, value uintptr) uintptr {
				calls = append(calls, 3)
				if utf16PtrToString((*uint16)(pointer(value))) != "Viva.Test" {
					t.Error("wrong AppID")
				}
				if failure == 3 {
					return 0x80004005
				}
				return 0
			})
			table[4] = syscall.NewCallback(func(this, slots, iid, result uintptr) uintptr {
				calls = append(calls, 4)
				if failure == 4 {
					return 0x80004005
				}
				*(*uint32)(pointer(slots)) = 10
				*(*uintptr)(pointer(result)) = uintptr(unsafe.Pointer(removed))
				return 0
			})
			table[5] = syscall.NewCallback(func(this, title, array uintptr) uintptr {
				t.Error("custom destinations would reinsert removed documents")
				return 0x80004005
			})
			table[6] = syscall.NewCallback(func(this, kind uintptr) uintptr {
				calls = append(calls, 6)
				if kind != 2 {
					t.Error("category is not Recent")
				}
				if failure == 6 {
					return 0x80004005
				}
				return 0
			})
			table[7] = syscall.NewCallback(func(this, tasks uintptr) uintptr {
				calls = append(calls, 7)
				if tasks != 123 {
					t.Error("lost user task collection")
				}
				if failure == 7 {
					return 0x80004005
				}
				return 0
			})
			table[8] = syscall.NewCallback(func(this uintptr) uintptr {
				calls = append(calls, 8)
				if failure == 8 {
					return 0x80004005
				}
				return 0
			})
			table[11] = syscall.NewCallback(func(this uintptr) uintptr { calls = append(calls, 11); return 0 })
			err := publishJumpList(uintptr(unsafe.Pointer(object)), "Viva.Test", 123, true)
			if failure < 0 {
				if err != nil || !reflect.DeepEqual(calls, []int{3, 4, 7, 6, 8}) || released != 1 {
					t.Fatalf("calls=%v releases=%d err=%v", calls, released, err)
				}
			} else {
				if err == nil {
					t.Fatalf("COM failure at slot %d was ignored", failure)
				}
				if failure > 4 && calls[len(calls)-1] != 11 {
					t.Fatalf("open list was not aborted: %v", calls)
				}
				if failure <= 4 && released != 0 {
					t.Fatalf("released a missing removed array: %d", released)
				}
			}
			runtime.KeepAlive(table)
			runtime.KeepAlive(removedTable)
			runtime.KeepAlive(removed)
			runtime.KeepAlive(object)
		})
	}
}

func TestDesktopJumpTaskUsesNativePathArgumentsAndIcon(t *testing.T) {
	err := withSTA(func() error {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		arguments := []string{"--new-window", `中文 spaced "quoted"`, ""}
		collection, err := createJumpTasks(executable, []platform.JumpListTask{{Title: "New Window", Arguments: arguments}})
		if err != nil {
			return err
		}
		defer release(&collection)
		var link uintptr
		if err := hresult(comCall3(collection, 4, 0, uintptr(unsafe.Pointer(&jumpShellLinkIID)), uintptr(unsafe.Pointer(&link)))); err != nil {
			return err
		}
		defer release(&link)
		var path, args, icon [32768]uint16
		if err := hresult(comCall4(link, 3, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0, 0)); err != nil {
			return err
		}
		if err := hresult(comCall2(link, 10, uintptr(unsafe.Pointer(&args[0])), uintptr(len(args)))); err != nil {
			return err
		}
		var index int32
		if err := hresult(comCall3(link, 16, uintptr(unsafe.Pointer(&icon[0])), uintptr(len(icon)), uintptr(unsafe.Pointer(&index)))); err != nil {
			return err
		}
		assertDesktopFileIdentity(t, syscall.UTF16ToString(path[:]), executable)
		assertDesktopFileIdentity(t, syscall.UTF16ToString(icon[:]), executable)
		if syscall.UTF16ToString(args[:]) != ComposeCommandLine(arguments) || index != 0 {
			t.Fatalf("link path=%q args=%q icon=%q index=%d", syscall.UTF16ToString(path[:]), syscall.UTF16ToString(args[:]), syscall.UTF16ToString(icon[:]), index)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertDesktopFileIdentity(t *testing.T, got, want string) {
	t.Helper()
	gotInfo, err := os.Stat(got)
	if err != nil {
		t.Fatal(err)
	}
	wantInfo, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	// The shell expands a CI temporary path's 8.3 spelling to its long name.
	if !os.SameFile(gotInfo, wantInfo) {
		t.Errorf("file=%q, want %q", got, want)
	}
}

func TestDesktopJumpListNativeCommit(t *testing.T) {
	if os.Getenv("VIVA_TEST_DESKTOP_JUMP_LIST") != "1" {
		t.Skip("requires an isolated Windows CI user")
	}
	setApplicationIdentity("Viva.DesktopIntegrationCI")
	application := &windowsApplication{}
	if err := application.SetJumpList(platform.JumpList{Recent: true, Tasks: []platform.JumpListTask{{Title: "New Window", Arguments: []string{"--new-window"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := application.SetJumpList(platform.JumpList{}); err != nil {
		t.Fatal(err)
	}
}
