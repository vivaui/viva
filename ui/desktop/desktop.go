// Package desktop shows a page in a window of the platform: Run for an application
// of one window, OpenWindow for one of several, and Configure for a host that
// owns its canvas. It is the one package of the page layer that depends on the
// platform runtime (package app); a page, a component and a test of either are
// written with package ui alone and link none of it.
//
//	func main() {
//		m := &model{}
//		if err := desktop.Run(app.Config{Title: "Hosts", Width: 480, Height: 360}, ui.PageConfig{View: m.page}); err != nil {
//			log.Fatal(err)
//		}
//	}
package desktop

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// Configure returns config with the page's Tree, Paint, TextInput, OnScroll,
// OnKey, OnShortcut, OnPointer and OnFileDrop:
//
//   - Tree: config's is adopted when the page was given none; a different one panics.
//   - Paint paints the page's view over the whole window.
//   - TextInput answers for the page's TextFields and asks config's for any other
//     focused field (a terminal of the application's, say).
//   - OnScroll scrolls an open Select, then the page's scroll areas, and gives
//     what they leave to config's.
//   - OnKey, OnShortcut and OnPointer give a DragState its drag, a Shortcut its
//     chord and a Control its own events, then config's the rest.
//   - OnFileDrop gives files dragged from the system to the FileDropState area
//     under them, then config's when no area is there.
//
// The page gets the system clipboard for its edit menus and selectable text. It
// gets the window's Invalidator, for its Effects and, with FollowSystemTheme,
// the appearance watch: PageConfig.Invalidator when it has one, else config's,
// else a new one. A window wakes only through its own Invalidator, so a
// PageConfig.Invalidator that is not an *app.Invalidator panics here rather
// than being replaced. OnClosed closes the page, cancelling
// its Effects and stopping that watch, before it runs config's OnClosed.
func Configure(page *ui.Page, config app.Config) app.Config {
	if page.GetConfig().View == nil {
		panic("desktop: Configure needs PageConfig.View, the function that declares the page")
	}
	page.Init(config.Tree)
	if config.Tree != nil && config.Tree != page.IdentityTree() {
		panic("desktop: Configure: the app.Config has another Tree than the page's; give NewPage the window's Tree")
	}
	if config.TextMenu == nil && !page.GetConfig().CanvasMenus {
		// The system's menu for a text field, in the words the page keeps.
		if config.TextMenu = page.GetConfig().EditMenu; config.TextMenu == nil {
			config.TextMenu = new(gfx.TextMenuLabels)
		}
	}
	attached := ui.Host{
		Tree: config.Tree, Paint: config.Paint, TextInput: config.TextInput,
		OnScroll: config.OnScroll, OnKey: config.OnKey, OnShortcut: config.OnShortcut, OnPointer: config.OnPointer,
		OnFileDrop: config.OnFileDrop, Clipboard: defaultClipboard(), ThreadID: app.ThreadID,
	}
	page.Attach(&attached)
	config.Tree, config.Paint, config.TextInput = attached.Tree, attached.Paint, attached.TextInput
	config.OnScroll, config.OnKey, config.OnShortcut, config.OnPointer = attached.OnScroll, attached.OnKey, attached.OnShortcut, attached.OnPointer
	config.OnFileDrop = attached.OnFileDrop
	invalidator := windowInvalidator(page.GetConfig().Invalidator, config.Invalidator)
	config.Invalidator = invalidator
	page.SetInvalidator(invalidator)
	if page.GetConfig().FollowSystemTheme && page.GetConfig().Theme == nil {
		page.OnClose(app.WatchSystemAppearance(func() {
			page.MarkThemeStale()
			invalidator.Invalidate()
		}))
	}
	closed := config.OnClosed
	config.OnClosed = func() {
		page.Close()
		if closed != nil {
			closed()
		}
	}
	return config
}

// windowInvalidator is the one Invalidator the page and its window share.
func windowInvalidator(fromPage window.Invalidator, fromConfig *app.Invalidator) *app.Invalidator {
	if fromPage == nil {
		if fromConfig != nil {
			return fromConfig
		}
		return new(app.Invalidator)
	}
	concrete, ok := fromPage.(*app.Invalidator)
	if !ok {
		panic("desktop: Configure: PageConfig.Invalidator wakes the window, so it is an *app.Invalidator; a page drawn by a host of its own takes any window.Invalidator, through ui.Host")
	}
	return concrete
}

// systemClipboard is the platform's text clipboard, as a page takes it.
type systemClipboard struct{}

func (systemClipboard) ClipboardText() (string, error)        { return app.ClipboardText() }
func (systemClipboard) SetClipboardText(text string) error    { return app.SetClipboardText(text) }
func (systemClipboard) SetPrimarySelection(text string) error { return app.SetPrimarySelection(text) }

type systemAsyncClipboard struct{ systemClipboard }

func (systemAsyncClipboard) ClipboardTextAsync(done func(string, error)) error {
	return app.ClipboardTextAsync(done)
}
func (systemAsyncClipboard) SetClipboardTextAsync(text string, done func(error)) error {
	return app.SetClipboardTextAsync(text, done)
}

func defaultClipboard() window.Clipboard {
	if !app.Supports(app.CapabilityClipboardText) && app.Supports(app.CapabilityClipboardTextAsync) {
		return systemAsyncClipboard{}
	}
	return systemClipboard{}
}

// systemAppearance is the platform's appearance, which a window page follows.
func systemAppearance() window.Appearance { return app.SystemAppearance() }

// Run opens a window that shows page, and blocks until it closes: an application
// in one call. page's View declares what the window shows, and its Theme, Styles
// and the rest configure the page. The config's Tree, Paint, TextInput and
// OnScroll are the page's (see Configure). For a native macOS window, call
// runtime.LockOSThread in an init function in package main and run from main to
// satisfy AppKit's main-thread requirement.
//
//	desktop.Run(app.Config{Title: "Hosts", Width: 480, Height: 360}, ui.PageConfig{View: m.page})
func Run(config app.Config, page ui.PageConfig) error {
	if page.Appearance == nil {
		page.Appearance = systemAppearance
	}
	p := ui.NewPage(page)
	defer p.Close() // the window may fail to open, which runs no OnClosed
	var canvas gfx.Canvas
	return app.RunCanvas(Configure(p, config), &canvas)
}

// applications are the applications the open pages were opened in, by
// OpenWindow. It is read and written on the window thread.
var applications = map[*ui.Page]*app.Application{}

// OpenWindow opens a window of application that paints page, and returns it. It
// is Run for an application with several windows (app.RunApplication): the
// window owns the canvas, and the page is closed, cancelling its Effects, when
// the window closes or fails to open. Call it where Application.OpenWindow may
// be called: the start callback of app.RunApplication or a window's callback.
//
//	app.RunApplication(func(a *app.Application) error {
//		_, err := desktop.OpenWindow(a, app.Config{Title: "Notes", Width: 720, Height: 480},
//			ui.PageConfig{View: m.page})
//		return err
//	})
//
// A page opened this way reaches its application with Application, so a click
// can open another window without the model keeping the application.
func OpenWindow(application *app.Application, config app.Config, page ui.PageConfig) (*app.Window, error) {
	if page.Appearance == nil {
		page.Appearance = systemAppearance
	}
	p := ui.NewPage(page)
	applications[p] = application
	p.OnClose(func() { delete(applications, p) })
	opened, err := application.OpenWindow(Configure(p, config), new(gfx.Canvas))
	if err != nil {
		p.Close()
		return nil, err
	}
	return opened, nil
}

// Application is the application whose window the page being declared was opened
// in by OpenWindow, so a handler can open more windows. It is nil for a page run
// by Run, or drawn into a window of someone else's.
func Application() *app.Application { return applications[ui.CurrentPage()] }

// OpenFileOptions and FileFilter describe the system's open-file picker: its
// title, the kinds of file it offers and whether it takes several.
type (
	OpenFileOptions = app.OpenFileOptions
	FileFilter      = app.FileFilter
)

// ErrOpenCanceled is what OpenFiles reports when the user closes the picker
// without choosing.
var ErrOpenCanceled = app.ErrCanceled

// OpenFiles presents the system's open-file picker and calls done once with the
// files the user chose, or with an error: ErrOpenCanceled when the picker was
// closed. The files read the same way as the ones dropped on a FileDropState,
// and ui.FilePath gives their paths. A native picker answers before OpenFiles
// returns; a browser's answers later, on the window's thread, and the window is
// painted again when it does, so done only has to record the result. A browser
// asks for the call to be made while a click is handled, so call it from the
// code that reacts to Clicked.
func OpenFiles(options OpenFileOptions, done func([]gfx.FileDropFile, error)) error {
	wake := ui.CurrentPage().GetInvalidator()
	return app.OpenFilesAsync(options, func(refs []app.FileRef, err error) {
		if err != nil {
			done(nil, err)
		} else {
			files := make([]gfx.FileDropFile, len(refs))
			for i, ref := range refs {
				files[i] = ref
			}
			done(files, nil)
		}
		if wake != nil {
			wake.Invalidate()
		}
	})
}
