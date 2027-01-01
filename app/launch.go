package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/internal/autostart"
)

// ErrAutostartUnsupported means this system has no login-start mechanism Viva
// drives.
var ErrAutostartUnsupported = autostart.ErrUnsupported

// Autostart describes how an application starts when the user logs in.
type Autostart struct {
	// ID is a stable name for the entry: letters, digits, dot, dash and
	// underscore. The application's identifier will do.
	ID string
	// Name is the program's display name for the system's startup list. Empty
	// means the ID.
	Name string
	// Args are passed to the program at login, for instance to start hidden.
	Args []string
	// Restart has the system start the program again when it ends in failure,
	// for one that has to keep running in the background. Only macOS can: on
	// Linux and Windows it is started at login and no more.
	Restart bool
}

// SetAutostart turns starting this program at login on or off for the current
// user: a launch agent on macOS, an autostart entry on Linux, a Run value on
// Windows. Nothing runs until the next login. It records the path of the
// running executable, so a program that moves must call it again.
func SetAutostart(entry Autostart, enabled bool) error {
	executable, err := ExecutablePath()
	if err != nil {
		return err
	}
	return autostart.Set(autostart.Entry{ID: entry.ID, Name: entry.Name, Executable: executable, Args: entry.Args, Restart: entry.Restart}, enabled)
}

// ExecutablePath is the file that starts this program again: os.Executable,
// except in an AppImage, whose program is on a mount that goes away with the
// process, so that it is the image itself.
func ExecutablePath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return startedFrom(executable, os.Getenv("APPIMAGE"), os.Getenv("APPDIR")), nil
}

// startedFrom is image when executable is inside the AppImage mounted at mount.
// A program that another AppImage started inherits the variables, but is not
// inside its mount.
func startedFrom(executable, image, mount string) string {
	if image != "" && mount != "" && strings.HasPrefix(executable, filepath.Clean(mount)+string(filepath.Separator)) {
		return image
	}
	return executable
}

// AutostartEnabled reports whether an entry with the id is installed.
func AutostartEnabled(id string) (bool, error) { return autostart.Enabled(id) }

// openURLHost is what a Host implements to receive links the system opens the
// application with.
type openURLHost interface {
	SetOpenURLHandler(handler func(url string))
}

// openFileHost is what a Host implements to receive documents the system opens
// the application with.
type openFileHost interface {
	SetOpenFileHandler(handler func(path string))
}

// openFileBatchHost is what a Host implements to receive batches of documents
// the system opens the application with, preserving the system's batch boundary.
type openFileBatchHost interface {
	SetOpenFilesHandler(handler func(paths []string))
}

// OnOpenURL sets who receives a link the system opens the application with: one
// whose scheme the application registered (viva.toml url_schemes). It is called
// on the event-loop thread, also for links that arrived while the application
// was starting. Call it from the startup callback.
//
// macOS delivers such links to the running program. Windows and Linux start a
// program with the link as an argument instead; package app/singleinstance carries
// it to the running copy, and the program reads it from its arguments at launch. Where the
// system delivers nothing, the handler is never called.
func (application *Application) OnOpenURL(handler func(url string)) {
	if application == nil || application.host == nil {
		return
	}
	if host, ok := application.host.(openURLHost); ok {
		host.SetOpenURLHandler(handler)
	}
}

// OnOpenFile sets who receives a document the system opens the application
// with: one of the types the application registered in viva.toml. It is called
// on the event-loop thread, also for documents that arrived while the
// application was starting. Call it from the startup callback.
//
// macOS delivers documents to the running program, as a path even when the
// system handed the document over as a file URL. Windows and Linux start the
// program with the path as an argument instead; package app/singleinstance
// carries it to the running copy, and the program reads it from its arguments
// at launch. Where the system delivers nothing, the handler is never called.
func (application *Application) OnOpenFile(handler func(path string)) {
	if application == nil || application.host == nil {
		return
	}
	if host, ok := application.host.(openFileHost); ok {
		host.SetOpenFileHandler(handler)
	}
}

// OnOpenFiles sets who receives each batch of documents the system opens the
// application with, preserving the batch boundary when the user opens multiple
// files or folders in one action. It is called on the event-loop thread, also
// for batches that arrived while the application was starting. On macOS this
// handler takes precedence over OnOpenFile until removed with OnOpenFiles(nil).
// A host supporting only OnOpenFile uses its single handler slot and delivers
// one path per call.
func (application *Application) OnOpenFiles(handler func(paths []string)) {
	if application == nil || application.host == nil {
		return
	}
	if host, ok := application.host.(openFileBatchHost); ok {
		host.SetOpenFilesHandler(handler)
		return
	}
	if host, ok := application.host.(openFileHost); ok {
		host.SetOpenFileHandler(singleDocumentHandler(handler))
	}
}

func singleDocumentHandler(handler func([]string)) func(string) {
	if handler == nil {
		return nil
	}
	return func(path string) { handler([]string{path}) }
}
