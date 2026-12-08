// Package hostbridge holds the process-wide registration hook for an external
// host backend installed through package host. Keeping this contract in a tiny
// internal package lets package app dispatch to an installed host without
// importing package host or internal/raster into applications that do not use
// them.
package hostbridge

import (
	"image"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// FileFilter mirrors app.FileFilter without creating an import cycle.
type FileFilter struct {
	Name    string
	Pattern string
}

// OpenFileOptions mirrors app.OpenFileOptions.
type OpenFileOptions struct {
	Title           string
	Filters         []FileFilter
	AllowMultiple   bool
	ShowHiddenFiles bool
}

// OpenDirectoryOptions mirrors app.OpenDirectoryOptions.
type OpenDirectoryOptions struct {
	Title            string
	InitialDirectory string
	ShowHiddenFiles  bool
}

// SaveFileOptions mirrors app.SaveFileOptions.
type SaveFileOptions struct {
	Title            string
	SuggestedName    string
	DefaultExtension string
	Filters          []FileFilter
}

// SaveFileCheckbox mirrors app.SaveFileCheckbox.
type SaveFileCheckbox struct {
	Label   string
	Checked bool
}

// SaveFileSelection mirrors app.SaveFileSelection.
type SaveFileSelection struct {
	Path    string
	Checked bool
}

// GlobalShortcut mirrors app.GlobalShortcut.
type GlobalShortcut struct {
	Key       string
	Modifiers gfx.Modifiers
}

// Notification mirrors app.Notification.
type Notification struct {
	Title string
	Body  string
}

// NotificationEvents mirrors app.NotificationEvents.
type NotificationEvents struct {
	OnActivate func()
	OnError    func(error)
}

// Autostart mirrors app.Autostart.
type Autostart struct {
	ID   string
	Name string
	Args []string
}

// OffscreenConfig describes an independent drawing target.
type OffscreenConfig struct {
	Width, Height int
	Scale         float64
	ClearColor    platform.Color
}

// Offscreen renders frames into RGBA images without a native window.
type Offscreen interface {
	Set(platform.Frame) error
	Image() (*image.RGBA, error)
	Close()
}

// Services holds the optional native platform service callbacks supplied by an
// installed external host. Absent callbacks report ErrUnsupported or the
// documented empty result; they never fall through to built-in desktop or
// browser services.
type Services struct {
	PreventSleep                func(reason string) (release func(), err error)
	Capabilities                func() uint64
	ClipboardFiles              func() ([]string, error)
	SetClipboardFiles           func(paths []string) error
	SetClipboardHTML            func(html, alt string) error
	SetClipboardImage           func(png []byte) error
	SetClipboardFilePromises    func(files []platform.FilePromise, released func()) error
	SetSensitiveClipboardText   func(value string) (func() (bool, error), error)
	SetRectangularClipboardText func(value string) error
	ClipboardTextWithFormat     func() (string, bool, error)
	StartFileDrag               func(paths []string, allowed platform.DragEffect) error
	StartFilePromiseDrag        func(files []platform.FilePromise) error
	SaveFileWithCheckbox        func(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error)
	RevealPath                  func(path string) error
	RegisterGlobalShortcut      func(s GlobalShortcut, pressed func()) (func(), error)

	RequestClipboardImage         func(func([]byte, error))
	ReduceMotion                  func() bool
	PreferredLanguages            func() []string
	ClipboardText                 func() (string, error)
	SetClipboardText              func(value string) error
	HasClipboardImage             func() bool
	ClipboardImagePNG             func() ([]byte, error)
	OnClipboardChange             func(notify func()) error
	SetCursor                     func(cursor uint8) error
	SetCursorImage                func(image *gfx.CursorImage) error
	OpenFiles                     func(options OpenFileOptions) ([]string, error)
	OpenFilesAsync                func(options OpenFileOptions, done func([]platform.FileRef, error)) error
	OpenDirectories               func(options OpenDirectoryOptions, multiple bool) ([]string, error)
	SaveFile                      func(options SaveFileOptions) (string, error)
	SaveFileAsync                 func(options SaveFileOptions, done func(platform.FileSink, error)) error
	OpenURL                       func(target string) error
	OpenWith                      func(executable, path string) error
	OpenInBrowser                 func(path string) error
	PlaySystemSound               func(sound uint8) error
	SendNotification              func(notification Notification) error
	ShowNotification              func(notification Notification, events NotificationEvents) (func(), error)
	RequestNotificationPermission func(done func(uint8, error)) error
	SetAutostart                  func(entry Autostart, enabled bool) error
	AutostartEnabled              func(id string) (bool, error)
	StoreSecret                   func(service, account string, secret []byte) error
	LoadSecret                    func(service, account string) ([]byte, error)
	DeleteSecret                  func(service, account string) error
	EnableCrashDumps              func(directory string) (string, error)
	ShowFatalError                func(title, message string)
	MonospaceFamilies             func() []string
	FontFamilies                  func() []string
	FontWeights                   func(family string) []int
	Appearance                    func() uint8
	WatchAppearance               func()
	SetAppearance                 func(appearance uint8)
	SetPrimarySelection           func(value string) error
	PrimarySelection              func() (string, error)
	SchemeHandlerAvailable        func(scheme string) (bool, error)
	FileIcon                      func(path string, pixels int) ([]byte, error)
	HighContrast                  func() bool
	WatchSettings                 func(func(platform.DesktopSetting)) func()
	DrawsWindowControls           func() bool
	TitlebarInsets                func() (leading, trailing float32)
	TextMenus                     func() bool
	Elevated                      func() bool
	StartElevated                 func(executable string, args []string) error
	LockKeys                      func() gfx.LockKeys
	ProtectUserData               func(data []byte) ([]byte, error)
	UnprotectUserData             func(sealed []byte) ([]byte, error)
}

// Backend is the adapted external host installed by host.Use.
type Backend struct {
	ExternallyDriven bool
	Run              func(platform.Config) error
	RunApplication   func(platform.ApplicationStart) error
	TextEngine       func() gfx.TextEngine
	NewOffscreen     func(OffscreenConfig) (Offscreen, error)
	Services         func() Services
}

var installed atomic.Pointer[Backend]

// Install stores b as the process-wide external host backend, or clears it when
// b is nil.
func Install(b *Backend) { installed.Store(b) }

// Selected returns the installed external host backend, or nil when built-in
// platform behavior is active.
func Selected() *Backend { return installed.Load() }
