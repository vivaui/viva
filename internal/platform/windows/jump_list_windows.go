package windows

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

var jumpDestinationClass = guid{0x77f10cf0, 0x3db5, 0x4966, [8]byte{0xb5, 0x20, 0xb7, 0xc5, 0x4f, 0xd3, 0x5e, 0xd6}}
var jumpDestinationIID = guid{0x6332debf, 0x87b5, 0x4670, [8]byte{0x90, 0xc0, 0x5e, 0x57, 0xb4, 0x08, 0xa4, 0x9e}}
var jumpCollectionClass = guid{0x2d3468c1, 0x36a7, 0x43b6, [8]byte{0xac, 0x24, 0xd3, 0xf0, 0x2f, 0xd9, 0x60, 0x7a}}
var jumpCollectionIID = guid{0x5632b1a4, 0xe38a, 0x400a, [8]byte{0x92, 0x8a, 0xd4, 0xcd, 0x63, 0x23, 0x02, 0x95}}
var jumpArrayIID = guid{0x92ca9dcd, 0x5622, 0x4bba, [8]byte{0xa8, 0x05, 0x5e, 0x9f, 0x54, 0x1b, 0xd8, 0xc9}}
var jumpShellLinkClass = guid{0x00021401, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var jumpShellLinkIID = guid{0x000214f9, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var jumpTitleKey = propertyKey{Format: guid{0xf29f85e0, 0x4ff9, 0x1068, [8]byte{0xab, 0x91, 0x08, 0x00, 0x2b, 0x27, 0xb3, 0xd9}}, ID: 2}

// SetJumpList uses the process identity established by the first Class-configured
// window. Reading it from the shell also keeps tasks under that window's button.
func (application *windowsApplication) SetJumpList(value platform.JumpList) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	id, err := currentApplicationID()
	if err != nil {
		return err
	}
	if id == "" {
		return fmt.Errorf("windows: Jump List needs a window with Config.Class")
	}
	return withSTA(func() error {
		var destination uintptr
		status, _, _ := createCOM.Call(uintptr(unsafe.Pointer(&jumpDestinationClass)), 0, classInProcess,
			uintptr(unsafe.Pointer(&jumpDestinationIID)), uintptr(unsafe.Pointer(&destination)))
		if err := hresult(status); err != nil {
			return fmt.Errorf("windows: create Jump List: %w", err)
		}
		defer release(&destination)
		var tasks uintptr
		if len(value.Tasks) > 0 {
			var err error
			tasks, err = createJumpTasks(executable, value.Tasks)
			if err != nil {
				return err
			}
			defer release(&tasks)
		}
		return publishJumpList(destination, id, tasks, value.Recent)
	})
}

func createJumpTasks(executable string, tasks []platform.JumpListTask) (uintptr, error) {
	var collection uintptr
	status, _, _ := createCOM.Call(uintptr(unsafe.Pointer(&jumpCollectionClass)), 0, classInProcess,
		uintptr(unsafe.Pointer(&jumpCollectionIID)), uintptr(unsafe.Pointer(&collection)))
	if err := hresult(status); err != nil {
		return 0, fmt.Errorf("windows: create Jump List tasks: %w", err)
	}
	for _, task := range tasks {
		if err := addJumpTask(collection, executable, task); err != nil {
			release(&collection)
			return 0, err
		}
	}
	return collection, nil
}

func createShellLink() (uintptr, error) {
	var link uintptr
	status, _, _ := createCOM.Call(uintptr(unsafe.Pointer(&jumpShellLinkClass)), 0, classInProcess,
		uintptr(unsafe.Pointer(&jumpShellLinkIID)), uintptr(unsafe.Pointer(&link)))
	return link, hresult(status)
}

func addJumpTask(collection uintptr, executable string, task platform.JumpListTask) error {
	link, err := createShellLink()
	if err != nil {
		return fmt.Errorf("windows: create Jump List task: %w", err)
	}
	defer release(&link)
	path, err := syscall.UTF16PtrFromString(executable)
	if err != nil {
		return err
	}
	arguments, err := syscall.UTF16PtrFromString(ComposeCommandLine(task.Arguments))
	if err != nil {
		return err
	}
	if err := hresult(comCall1(link, 20 /* SetPath */, uintptr(unsafe.Pointer(path)))); err != nil {
		return fmt.Errorf("windows: set Jump List task executable: %w", err)
	}
	if err := hresult(comCall1(link, 11 /* SetArguments */, uintptr(unsafe.Pointer(arguments)))); err != nil {
		return fmt.Errorf("windows: set Jump List task arguments: %w", err)
	}
	// Application tasks need an icon as well as non-empty arguments and a title.
	if err := hresult(comCall2(link, 17 /* SetIconLocation */, uintptr(unsafe.Pointer(path)), 0)); err != nil {
		return fmt.Errorf("windows: set Jump List task icon: %w", err)
	}
	if err := setJumpTaskTitle(link, task.Title); err != nil {
		return err
	}
	if err := hresult(comCall1(collection, 5 /* AddObject */, link)); err != nil {
		return fmt.Errorf("windows: append Jump List task: %w", err)
	}
	return nil
}

func setJumpTaskTitle(link uintptr, title string) error {
	var store uintptr
	if err := hresult(comCall2(link, 0 /* QueryInterface */, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&store)))); err != nil {
		return fmt.Errorf("windows: get Jump List task properties: %w", err)
	}
	defer release(&store)
	encoded, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	value := stringProperty{Kind: 31 /* VT_LPWSTR */, Text: encoded}
	err = hresult(comCall2(store, 6 /* SetValue */, uintptr(unsafe.Pointer(&jumpTitleKey)), uintptr(unsafe.Pointer(&value))))
	// SetValue copies the borrowed string; it must not be PropVariantClear'd.
	runtime.KeepAlive(encoded)
	if err != nil {
		return fmt.Errorf("windows: set Jump List task title: %w", err)
	}
	if err := hresult(comCall0(store, 7 /* Commit */)); err != nil {
		return fmt.Errorf("windows: commit Jump List task title: %w", err)
	}
	return nil
}

func publishJumpList(destination uintptr, id string, tasks uintptr, recent bool) error {
	encoded, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return err
	}
	if err := hresult(comCall1(destination, 3 /* SetAppID */, uintptr(unsafe.Pointer(encoded)))); err != nil {
		return fmt.Errorf("windows: set Jump List identity: %w", err)
	}
	var slots uint32
	var removed uintptr
	if err := hresult(comCall3(destination, 4 /* BeginList */, uintptr(unsafe.Pointer(&slots)), uintptr(unsafe.Pointer(&jumpArrayIID)), uintptr(unsafe.Pointer(&removed)))); err != nil {
		return fmt.Errorf("windows: begin Jump List: %w", err)
	}
	defer release(&removed)
	committed := false
	defer func() {
		if !committed {
			comCall0(destination, 11 /* AbortList */)
		}
	}()
	if tasks != 0 {
		if err := hresult(comCall1(destination, 7 /* AddUserTasks */, tasks)); err != nil {
			return fmt.Errorf("windows: add Jump List tasks: %w", err)
		}
	}
	// The shell owns Recent and honors a user's removed entries. Reconstructing
	// a custom file category from application history would restore those files.
	if recent {
		if err := hresult(comCall1(destination, 6 /* AppendKnownCategory */, 2 /* KDC_RECENT */)); err != nil {
			return fmt.Errorf("windows: add Jump List Recent category: %w", err)
		}
	}
	if err := hresult(comCall0(destination, 8 /* CommitList */)); err != nil {
		return fmt.Errorf("windows: commit Jump List: %w", err)
	}
	committed = true
	return nil
}
