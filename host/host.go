//go:generate go run ./internal/gen/cmd ..

// Package host exposes Viva's native platform contracts for external hosts
// (for example, platforms compiled with -tags viva_host). An external host
// installs a Backend with Use before running an application; controls, layout
// and application code keep using the normal Viva packages.
//
// Experimental: this package and its subpackages track Viva's internal
// platform, scene, render and input contracts and carry no backwards
// compatibility promise between releases.
//
// Ordinary applications that do not import package host link none of it.
package host

import (
	"errors"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/hostbridge"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textmetrics"
)

// Backend is a native platform implementation. A host installs it with Use
// before running the application. The regular painter, controls and input
// router produce Config and Frame; a backend owns native windows and their
// renderer. It must consume borrowed frames before invoking another framework
// callback.
type Backend interface {
	Run(Config) error
	RunApplication(ApplicationStart) error
	TextEngine() gfx.TextEngine
	Services() Services
}

// HostedBackend is a backend whose native host owns the event loop. Run and
// RunApplication register windows and return; each window must invoke OnClosed
// exactly once when its native session ends. Desktop backends block normally.
type HostedBackend interface {
	Backend
	ExternallyDriven() bool
}

// OffscreenConfig describes an independent drawing target. An offscreen
// backend owns its device and synchronization; it need not create a window.
type OffscreenConfig = hostbridge.OffscreenConfig

// Offscreen renders frames into RGBA images without a native window.
type Offscreen = hostbridge.Offscreen

// OffscreenBackend optionally implements headless snapshots with the same
// frames and text input representation used by native windows.
type OffscreenBackend interface {
	NewOffscreen(OffscreenConfig) (Offscreen, error)
}

// NewOffscreen creates an offscreen drawing target from the installed backend
// when it implements OffscreenBackend.
func NewOffscreen(config OffscreenConfig) (Offscreen, error) {
	if b := hostbridge.Selected(); b != nil && b.NewOffscreen != nil {
		return b.NewOffscreen(config)
	}
	return nil, app.ErrUnsupported
}

// Services are optional native services. Missing operations report
// app.ErrUnsupported or the documented empty result rather than falling through
// to a simulated clipboard or built-in desktop backend. Functions run on the
// backend's serial event-loop thread unless documented otherwise by the
// corresponding public app API.
type Services struct {
	PreventSleep                func(reason string) (release func(), err error)
	Capabilities                func() app.Capabilities
	ClipboardFiles              func() ([]string, error)
	SetClipboardFiles           func(paths []string) error
	SetClipboardHTML            func(html, alt string) error
	SetClipboardImage           func(png []byte) error
	SetClipboardFilePromises    func(files []app.FilePromise, released func()) error
	SetSensitiveClipboardText   func(value string) (func() (bool, error), error)
	SetRectangularClipboardText func(value string) error
	ClipboardTextWithFormat     func() (string, bool, error)
	StartFileDrag               func(paths []string, allowed app.FileDragEffect) error
	StartFilePromiseDrag        func(files []app.FilePromise) error
	SaveFileWithCheckbox        func(options app.SaveFileOptions, checkbox app.SaveFileCheckbox) (app.SaveFileSelection, error)
	RevealPath                  func(path string) error
	RegisterGlobalShortcut      func(s app.GlobalShortcut, pressed func()) (func(), error)

	RequestClipboardImage         func(func([]byte, error))
	ReduceMotion                  func() bool
	PreferredLanguages            func() []string
	ClipboardText                 func() (string, error)
	SetClipboardText              func(value string) error
	HasClipboardImage             func() bool
	ClipboardImagePNG             func() ([]byte, error)
	OnClipboardChange             func(notify func()) error
	SetCursor                     func(cursor app.Cursor) error
	SetCursorImage                func(image *gfx.CursorImage) error
	OpenFiles                     func(options app.OpenFileOptions) ([]string, error)
	OpenFilesAsync                func(options app.OpenFileOptions, done func([]FileRef, error)) error
	OpenDirectories               func(options app.OpenDirectoryOptions, multiple bool) ([]string, error)
	SaveFile                      func(options app.SaveFileOptions) (string, error)
	SaveFileAsync                 func(options app.SaveFileOptions, done func(FileSink, error)) error
	OpenURL                       func(target string) error
	OpenWith                      func(executable, path string) error
	OpenInBrowser                 func(path string) error
	PlaySystemSound               func(sound app.SystemSound) error
	SendNotification              func(notification app.Notification) error
	ShowNotification              func(notification app.Notification, events app.NotificationEvents) (func(), error)
	RequestNotificationPermission func(done func(app.NotificationPermission, error)) error
	SetAutostart                  func(entry app.Autostart, enabled bool) error
	AutostartEnabled              func(id string) (bool, error)
	StoreSecret                   func(service, account string, secret []byte) error
	LoadSecret                    func(service, account string) ([]byte, error)
	DeleteSecret                  func(service, account string) error
	EnableCrashDumps              func(directory string) (string, error)
	ShowFatalError                func(title, message string)
	MonospaceFamilies             func() []string
	FontFamilies                  func() []string
	FontWeights                   func(family string) []int
	Appearance                    func() app.Appearance
	WatchAppearance               func()
	SetAppearance                 func(appearance app.Appearance)
	SetPrimarySelection           func(value string) error
	PrimarySelection              func() (string, error)
	SchemeHandlerAvailable        func(scheme string) (bool, error)
	FileIcon                      func(path string, pixels int) ([]byte, error)
	HighContrast                  func() bool
	WatchSettings                 func(func(DesktopSetting)) func()
	// DrawsWindowControls reports whether Viva should draw custom-titlebar buttons.
	// A missing callback leaves them to the host; absent TitlebarInsets returns zero.
	DrawsWindowControls func() bool
	TitlebarInsets      func() (leading, trailing float32)
	// TextMenus reports whether the host shows its own context menu for text fields.
	TextMenus func() bool
	// NativeTextures reports whether the host's renderer draws shared GPU
	// textures (gfx.NativeTexture) in Frame.TextLabels. Installing a video
	// factory through host/media.UseFactory also enables native textures.
	NativeTextures    func() bool
	Elevated          func() bool
	StartElevated     func(executable string, args []string) error
	LockKeys          func() gfx.LockKeys
	ProtectUserData   func(data []byte) ([]byte, error)
	UnprotectUserData func(sealed []byte) ([]byte, error)
}

// Use selects an external native backend before app.RunCanvas or
// app.RunApplication. Passing nil restores the default platform backend.
// Installations must not overlap a live native application; they are
// process-level startup wiring.
func Use(backend Backend) error {
	if backend == nil {
		platform.SetHostNativeTextures(false)
		hostbridge.Install(nil)
		return nil
	}
	if backend.TextEngine() == nil {
		return errors.New("host: a native backend must provide its text engine")
	}
	hosted, ok := backend.(HostedBackend)
	driven := ok && hosted.ExternallyDriven()
	var offscreenFn func(OffscreenConfig) (Offscreen, error)
	if ob, ok := backend.(OffscreenBackend); ok {
		offscreenFn = ob.NewOffscreen
	}
	svc := backend.Services()
	platform.SetHostNativeTextures(svc.NativeTextures != nil && svc.NativeTextures())
	hostbridge.Install(&hostbridge.Backend{
		ExternallyDriven: driven,
		Run:              backend.Run,
		RunApplication:   backend.RunApplication,
		TextEngine:       backend.TextEngine,
		NewOffscreen:     offscreenFn,
		Services:         func() hostbridge.Services { return adaptServices(backend.Services()) },
	})
	return nil
}

func adaptServices(s Services) hostbridge.Services {
	out := hostbridge.Services{
		PreventSleep:                s.PreventSleep,
		ClipboardFiles:              s.ClipboardFiles,
		SetClipboardFiles:           s.SetClipboardFiles,
		SetClipboardHTML:            s.SetClipboardHTML,
		SetClipboardImage:           s.SetClipboardImage,
		SetClipboardFilePromises:    s.SetClipboardFilePromises,
		SetSensitiveClipboardText:   s.SetSensitiveClipboardText,
		SetRectangularClipboardText: s.SetRectangularClipboardText,
		ClipboardTextWithFormat:     s.ClipboardTextWithFormat,
		StartFileDrag:               s.StartFileDrag,
		StartFilePromiseDrag:        s.StartFilePromiseDrag,
		RevealPath:                  s.RevealPath,
		RequestClipboardImage:       s.RequestClipboardImage,
		ReduceMotion:                s.ReduceMotion,
		PreferredLanguages:          s.PreferredLanguages,
		ClipboardText:               s.ClipboardText,
		SetClipboardText:            s.SetClipboardText,
		HasClipboardImage:           s.HasClipboardImage,
		ClipboardImagePNG:           s.ClipboardImagePNG,
		OnClipboardChange:           s.OnClipboardChange,
		SetCursorImage:              s.SetCursorImage,
		OpenURL:                     s.OpenURL,
		OpenWith:                    s.OpenWith,
		OpenInBrowser:               s.OpenInBrowser,
		AutostartEnabled:            s.AutostartEnabled,
		StoreSecret:                 s.StoreSecret,
		LoadSecret:                  s.LoadSecret,
		DeleteSecret:                s.DeleteSecret,
		EnableCrashDumps:            s.EnableCrashDumps,
		ShowFatalError:              s.ShowFatalError,
		MonospaceFamilies:           s.MonospaceFamilies,
		FontFamilies:                s.FontFamilies,
		FontWeights:                 s.FontWeights,
		WatchAppearance:             s.WatchAppearance,
		SetPrimarySelection:         s.SetPrimarySelection,
		PrimarySelection:            s.PrimarySelection,
		SchemeHandlerAvailable:      s.SchemeHandlerAvailable,
		FileIcon:                    s.FileIcon,
		HighContrast:                s.HighContrast,
		WatchSettings:               s.WatchSettings,
		DrawsWindowControls:         s.DrawsWindowControls,
		TitlebarInsets:              s.TitlebarInsets,
		TextMenus:                   s.TextMenus,
		Elevated:                    s.Elevated,
		StartElevated:               s.StartElevated,
		LockKeys:                    s.LockKeys,
		ProtectUserData:             s.ProtectUserData,
		UnprotectUserData:           s.UnprotectUserData,
	}
	if s.Capabilities != nil {
		out.Capabilities = func() uint64 { return uint64(s.Capabilities()) }
	}
	if s.SetCursor != nil {
		out.SetCursor = func(c uint8) error { return s.SetCursor(app.Cursor(c)) }
	}
	if s.PlaySystemSound != nil {
		out.PlaySystemSound = func(sound uint8) error { return s.PlaySystemSound(app.SystemSound(sound)) }
	}
	if s.Appearance != nil {
		out.Appearance = func() uint8 { return uint8(s.Appearance()) }
	}
	if s.SetAppearance != nil {
		out.SetAppearance = func(v uint8) { s.SetAppearance(app.Appearance(v)) }
	}
	if s.OpenFiles != nil {
		out.OpenFiles = func(o hostbridge.OpenFileOptions) ([]string, error) {
			return s.OpenFiles(app.OpenFileOptions{
				Title:           o.Title,
				Filters:         toAppFilters(o.Filters),
				AllowMultiple:   o.AllowMultiple,
				ShowHiddenFiles: o.ShowHiddenFiles,
			})
		}
	}
	if s.OpenFilesAsync != nil {
		out.OpenFilesAsync = func(o hostbridge.OpenFileOptions, done func([]FileRef, error)) error {
			return s.OpenFilesAsync(app.OpenFileOptions{
				Title:           o.Title,
				Filters:         toAppFilters(o.Filters),
				AllowMultiple:   o.AllowMultiple,
				ShowHiddenFiles: o.ShowHiddenFiles,
			}, done)
		}
	}
	if s.OpenDirectories != nil {
		out.OpenDirectories = func(o hostbridge.OpenDirectoryOptions, multiple bool) ([]string, error) {
			return s.OpenDirectories(app.OpenDirectoryOptions{
				Title:            o.Title,
				InitialDirectory: o.InitialDirectory,
				ShowHiddenFiles:  o.ShowHiddenFiles,
			}, multiple)
		}
	}
	if s.SaveFile != nil {
		out.SaveFile = func(o hostbridge.SaveFileOptions) (string, error) {
			return s.SaveFile(app.SaveFileOptions{
				Title:            o.Title,
				SuggestedName:    o.SuggestedName,
				DefaultExtension: o.DefaultExtension,
				Filters:          toAppFilters(o.Filters),
			})
		}
	}
	if s.SaveFileAsync != nil {
		out.SaveFileAsync = func(o hostbridge.SaveFileOptions, done func(FileSink, error)) error {
			return s.SaveFileAsync(app.SaveFileOptions{
				Title:            o.Title,
				SuggestedName:    o.SuggestedName,
				DefaultExtension: o.DefaultExtension,
				Filters:          toAppFilters(o.Filters),
			}, done)
		}
	}
	if s.SaveFileWithCheckbox != nil {
		out.SaveFileWithCheckbox = func(o hostbridge.SaveFileOptions, cb hostbridge.SaveFileCheckbox) (hostbridge.SaveFileSelection, error) {
			sel, err := s.SaveFileWithCheckbox(app.SaveFileOptions{
				Title:            o.Title,
				SuggestedName:    o.SuggestedName,
				DefaultExtension: o.DefaultExtension,
				Filters:          toAppFilters(o.Filters),
			}, app.SaveFileCheckbox{Label: cb.Label, Checked: cb.Checked})
			return hostbridge.SaveFileSelection{Path: sel.Path, Checked: sel.Checked}, err
		}
	}
	if s.RegisterGlobalShortcut != nil {
		out.RegisterGlobalShortcut = func(gs hostbridge.GlobalShortcut, pressed func()) (func(), error) {
			return s.RegisterGlobalShortcut(app.GlobalShortcut{Key: gs.Key, Modifiers: gs.Modifiers}, pressed)
		}
	}
	if s.SendNotification != nil {
		out.SendNotification = func(n hostbridge.Notification) error {
			return s.SendNotification(app.Notification{Title: n.Title, Body: n.Body})
		}
	}
	if s.ShowNotification != nil {
		out.ShowNotification = func(n hostbridge.Notification, e hostbridge.NotificationEvents) (func(), error) {
			return s.ShowNotification(app.Notification{Title: n.Title, Body: n.Body}, app.NotificationEvents{
				OnActivate: e.OnActivate,
				OnError:    e.OnError,
			})
		}
	}
	if s.RequestNotificationPermission != nil {
		out.RequestNotificationPermission = func(done func(uint8, error)) error {
			return s.RequestNotificationPermission(func(p app.NotificationPermission, err error) {
				done(uint8(p), err)
			})
		}
	}
	if s.SetAutostart != nil {
		out.SetAutostart = func(a hostbridge.Autostart, enabled bool) error {
			return s.SetAutostart(app.Autostart{ID: a.ID, Name: a.Name, Args: a.Args}, enabled)
		}
	}
	return out
}

func toAppFilters(filters []hostbridge.FileFilter) []app.FileFilter {
	if len(filters) == 0 {
		return nil
	}
	out := make([]app.FileFilter, len(filters))
	for i, f := range filters {
		out[i] = app.FileFilter{Name: f.Name, Pattern: f.Pattern}
	}
	return out
}

// AppearanceChanged reports an observed system appearance change to the normal
// application watchers. Backends call it on their serial UI executor.
func AppearanceChanged() { platform.NotifyAppearanceChanged() }

// TextEditingCommand and TextHistoryCommand share Viva's native editor
// shortcut rules with external platform backends.
func TextEditingCommand(e KeyEvent) (TextCommand, bool) {
	return platform.TextEditingCommand(e)
}

func TextHistoryCommand(e KeyEvent) (TextCommand, bool) {
	return platform.TextHistoryCommand(e)
}

// TextClipboardAction and TextClipboardEvent apply the same clipboard,
// secure-input and undo-unit rules as the built-in editors.
func TextClipboardAction(event KeyEvent) byte {
	return platform.TextClipboardAction(event)
}

func TextClipboardEvent(state TextState, secure bool, action byte,
	read func() (string, error), write func(string) error) (TextEvent, bool, error) {
	return platform.TextClipboardEvent(state, secure, action, read, write)
}

// LabelBaseline and the terminal helpers share the layout conventions used by
// the built-in renderers. They contain no native platform calls.
func LabelBaseline(height int, size float64) int {
	return platform.LabelBaseline(height, size)
}

func TerminalPreeditCellWidth(size float32) float32 {
	return size * textmetrics.MonoAdvance
}

func TerminalPreeditColumn(value string, offset int) int {
	return platform.TerminalPreeditColumn(value, offset)
}

func TerminalPreeditRuns(dst []gfx.TextRun, value string, color gfx.Color) []gfx.TextRun {
	return platform.TerminalPreeditRuns(dst, value, color)
}
