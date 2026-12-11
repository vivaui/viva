package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// DocumentIdentity is the document a native window represents. An empty Path
// clears the represented file; Edited remains meaningful for an untitled draft.
type DocumentIdentity struct {
	Path   string
	Edited bool
}

// JumpListTask starts this executable with Arguments from its Windows taskbar menu.
// Windows requires at least one launch argument for an application task.
type JumpListTask struct {
	Title     string
	Arguments []string
}

// JumpList is the current executable's taskbar tasks and optional Recent category.
type JumpList struct {
	Tasks  []JumpListTask
	Recent bool
}

// Minimize asks the window manager to minimize a window without hiding or closing it.
func (window *Window) Minimize() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	control, ok := window.control.(interface{ Minimize() error })
	if !ok {
		return fmt.Errorf("%w: minimizing windows", ErrUnsupported)
	}
	return control.Minimize()
}

// SetDocumentIdentity changes the native document metadata where the platform has it.
func (window *Window) SetDocumentIdentity(value DocumentIdentity) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	if !utf8.ValidString(value.Path) || strings.IndexByte(value.Path, 0) >= 0 || value.Path != "" && !filepath.IsAbs(value.Path) {
		return fmt.Errorf("app: document path must be absolute UTF-8 without NUL bytes")
	}
	control, ok := window.control.(interface{ SetDocumentIdentity(DocumentIdentity) error })
	if !ok {
		return fmt.Errorf("%w: native document identity", ErrUnsupported)
	}
	return control.SetDocumentIdentity(value)
}

// SetDockMenu replaces the macOS Dock icon's context menu. Nil clears it.
// It may be called from any goroutine; macOS builds and installs the menu on
// the application thread. Off-thread calls are queued only while the
// application is running; accepted calls are drained before its event loop
// stops, and calls after it stops return an error.
func (application *Application) SetDockMenu(items []MenuBarItem) error {
	if application == nil || application.host == nil {
		return fmt.Errorf("app: application is not running")
	}
	if err := validateDockItems(items); err != nil {
		return err
	}
	host, ok := application.host.(interface{ SetDockMenu([]MenuBarItem) error })
	if !ok {
		return fmt.Errorf("%w: the Dock menu", ErrUnsupported)
	}
	return host.SetDockMenu(application.menuBarItems(items))
}

func validateDockItems(items []MenuBarItem) error {
	for _, item := range items {
		if !utf8.ValidString(item.Title) || strings.IndexByte(item.Title, 0) >= 0 {
			return fmt.Errorf("app: Dock menu titles must be valid UTF-8 without NUL bytes")
		}
		if err := validateDockItems(item.Submenu); err != nil {
			return err
		}
	}
	return nil
}

// SetJumpList replaces the Windows taskbar menu's application tasks. Open a
// window with Config.Class first to establish the process's taskbar identity.
func (application *Application) SetJumpList(value JumpList) error {
	if application == nil || application.host == nil {
		return fmt.Errorf("app: application is not running")
	}
	owned := JumpList{Recent: value.Recent, Tasks: make([]JumpListTask, len(value.Tasks))}
	for index, task := range value.Tasks {
		if strings.TrimSpace(task.Title) == "" || !utf8.ValidString(task.Title) || strings.IndexByte(task.Title, 0) >= 0 {
			return fmt.Errorf("app: Jump List task title must be non-empty UTF-8 without NUL bytes")
		}
		if len(task.Arguments) == 0 {
			return fmt.Errorf("app: Jump List task must have at least one launch argument")
		}
		for _, argument := range task.Arguments {
			if !utf8.ValidString(argument) || strings.IndexByte(argument, 0) >= 0 {
				return fmt.Errorf("app: Jump List arguments must be valid UTF-8 without NUL bytes")
			}
		}
		owned.Tasks[index] = JumpListTask{Title: task.Title, Arguments: append([]string(nil), task.Arguments...)}
	}
	host, ok := application.host.(interface{ SetJumpList(JumpList) error })
	if !ok {
		return fmt.Errorf("%w: the Windows Jump List", ErrUnsupported)
	}
	return host.SetJumpList(owned)
}

// AddRecentDocument asks the desktop to remember an existing local document.
// Driver-backed runs record it without system writes. Windows requires
// Config.Class on the first window to establish an explicit application
// identity. Linux currently returns ErrUnsupported: shared XBEL snapshots
// cannot preserve another application's interleaved update. macOS queues
// off-main-thread requests only while the application accepts event-loop work,
// drains accepted requests before stopping, and returns an error after stop.
// An off-thread call waits for the main-thread result; do not synchronously
// join that call from the event-loop thread.
// OS privacy settings may omit a requested history entry.
func AddRecentDocument(path string) error {
	if !utf8.ValidString(path) || strings.IndexByte(path, 0) >= 0 || !filepath.IsAbs(path) {
		return fmt.Errorf("app: recent document path must be absolute UTF-8 without NUL bytes")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("app: recent document is not a regular file")
	}
	if err, handled := driverAddRecentDocument(path); handled {
		return err
	}
	return nativeAddRecentDocument(path)
}
