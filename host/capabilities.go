package host

// Optional Window capability interfaces. A host's Window implementation may
// satisfy any subset of these (alongside the generated WindowSizer,
// WindowMover, and WindowIconSetter interfaces) so the corresponding app.Window
// methods work without falling back to ErrUnsupported.

// WindowFullscreen enables app.Window.SetFullscreen and app.Window.Fullscreen.
type WindowFullscreen interface {
	SetFullscreen(fullscreen bool) error
	Fullscreen() bool
}

// WindowMonitors enables app.Window.Monitors and
// app.Window.SetFullscreenAllMonitors.
type WindowMonitors interface {
	Monitors() ([]Monitor, error)
	SetFullscreenAllMonitors(fullscreen bool) error
}

// WindowTitle enables app.Window.SetTitle.
type WindowTitle interface {
	SetTitle(title string) error
}

// WindowAlwaysOnTop enables app.Window.SetAlwaysOnTop.
type WindowAlwaysOnTop interface {
	SetAlwaysOnTop(enabled bool) error
}

// WindowDecoration enables app.Window.SetDecorated.
type WindowDecoration interface {
	SetDecorated(decorated bool, done func(error)) error
}

// WindowWatermark enables app.Window.SetWatermark and Config.Watermark.
type WindowWatermark interface {
	SetWatermark(watermark Watermark) error
}

// WindowShortcutCapturer enables app.Window.CaptureSystemShortcuts.
type WindowShortcutCapturer interface {
	CaptureSystemShortcuts(capture bool) error
}

// Optional Application capability interfaces. A host's Application
// implementation may satisfy any subset of these so the corresponding
// app.Application methods reach the native host.

// ApplicationMenuBar enables app.Application.SetMenuBar.
type ApplicationMenuBar interface {
	SetMenuBar(menus []MenuBarMenu) error
}

// ApplicationDragPreview marks an Application whose windows can host a
// DragPreview (WindowPreview mode).
type ApplicationDragPreview interface {
	SupportsDragPreview()
}

// ApplicationOpenURL enables app.Application.OnOpenURL.
type ApplicationOpenURL interface {
	SetOpenURLHandler(handler func(url string))
}

// ApplicationOpenFile enables app.Application.OnOpenFile.
type ApplicationOpenFile interface {
	SetOpenFileHandler(handler func(path string))
}

// ApplicationQuitRequest enables app.Application.OnQuitRequest.
type ApplicationQuitRequest interface {
	SetQuitRequestHandler(handler func())
}

// ApplicationReopen enables app.Application.OnReopen.
type ApplicationReopen interface {
	SetReopenHandler(handler func())
}

// LocatedFileRef is an optional FileRef extension for hosts whose async file
// picker (Services.OpenFilesAsync) can expose an absolute file system path via
// app.FileRef.Path.
type LocatedFileRef interface {
	FileRef
	Path() string
}
