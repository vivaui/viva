//go:build darwin || windows || linux || (js && wasm)

package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

const driverSaveFileQueueSize = 8
const driverOpenFilesQueueSize = 8
const driverOpenDirectoryQueueSize = 8

type driverGlobalBinding struct {
	shortcut GlobalShortcut
	pressed  func()
}

type driverSystem struct {
	recentMu          sync.Mutex
	recentDocument    string
	hasRecentDocument bool
	globalBindings    []*driverGlobalBinding
	globalMu          sync.Mutex
	driver            *Driver
	clipboardImage    []byte   // PNG bytes; the clipboard holds this or text, never both
	clipboardFiles    []string // paths of copied files, held beside the text a file manager adds
	// clipboardPromises are the files put on the clipboard without producing
	// their content (see driverSetClipboardFilePromises), and promiseReleased
	// runs once when something else replaces them.
	clipboardPromises []FilePromise
	promiseReleased   func()
	clipboardHTML     string                 // the rich flavour SetClipboardHTML last wrote beside the plain one
	primary           string                 // the primary selection (Linux only), private like the clipboard
	schemes           []string               // the URL schemes SetSchemeHandlers declared as registered
	schemeRoutes      map[string]SchemeRoute // the handler each scheme routes to in this run
	priorSchemeRoutes map[string]SchemeRoute // exact routes before claim, keyed by scheme
	sleepMu           sync.Mutex
	sleep             map[string]int // sleep-prevention reasons this run holds, with their counts
	// elevatedStarts are the command lines the application asked StartElevated
	// to start, and elevatedResult is what the next requests answer.
	elevatedMu     sync.Mutex
	elevatedStarts [][]string
	elevatedResult error
	// dragFiles and dragAllowed are what the application last asked to drag out
	// of a driver-backed window, and dragTaken is the effect the driver's target
	// took from them; see driverStartFileDrag. dragPromises is the same for a
	// drag whose content the application produces on demand.
	dragFiles    []string
	dragAllowed  platform.DragEffect
	dragTaken    platform.DragEffect
	dragPromises []FilePromise
}

type driverSaveFileResponse struct {
	path         string
	checked      bool
	withCheckbox bool
	err          error
}

type driverOpenPathsResponse struct {
	paths []string
	err   error
}

var activeDriverSystem atomic.Pointer[driverSystem]

// A worker may finish after a driver closes, or before a tool's first driver
// opens. Once a process has installed a driver or a replacement runner, its
// RevealPath calls must never fall through to a real file manager.
var nonNativeSystemUsed atomic.Bool

func markNonNativeSystemUsed() { nonNativeSystemUsed.Store(true) }

var revealedPaths struct {
	sync.Mutex
	path string
	ok   bool
}

// trashedPaths records MoveToTrash requests of a driver-backed run, which
// never move a file: like the file manager, the trash is process-wide.
var trashedPaths struct {
	sync.Mutex
	path string
	ok   bool
}
var driverSystems struct {
	sync.Mutex
	values []*driverSystem
}

func driverClipboardText() (string, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedRead(func(services *HostedServices) func() (string, error) { return services.ClipboardText })
	}
	return system.driver.clipboard, nil, true
}

func driverSetClipboardText(value string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedWrite(func(services *HostedServices) func(string) error { return services.SetClipboardText }, value)
	}
	system.driver.SetClipboard(value)
	return nil, true
}

func driverSetSensitiveClipboardText(value string) (func() (bool, error), error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, nil, false
	}
	driver := system.driver
	driver.SetClipboard(value)
	driver.clipboardSensitive = true
	generation := driver.clipboardGeneration
	return func() (bool, error) {
		if driver.clipboardGeneration != generation {
			return false, nil
		}
		driver.SetClipboard("")
		return true, nil
	}, nil, true
}

func driverSetRectangularClipboardText(value string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.SetClipboard(value)
	system.driver.clipboardRectangular = true
	return nil, true
}

func driverClipboardTextWithFormat() (string, bool, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return "", false, nil, false
	}
	return system.driver.clipboard, system.driver.clipboardRectangular, nil, true
}

// SetClipboardHTML makes the driver's private clipboard hold both flavours of a
// rich copy, as SetClipboardHTML does on the system clipboard: html beside alt
// as the plain text, replacing the image and the files. An empty html writes
// alt as plain text only, like SetClipboard.
func (driver *Driver) SetClipboardHTML(html, alt string) {
	driver.releaseClipboardPromises()
	driver.clipboardGeneration++
	driver.system.clipboardHTML = html
	driver.clipboard, driver.system.clipboardImage, driver.system.clipboardFiles = alt, nil, nil
	driver.clipboardRectangular = false
	driver.clipboardSensitive = false
}

// ClipboardHTML is the rich flavour the driver's private clipboard holds, ""
// when the last copy was plain. The string is the driver's own; do not modify
// it.
func (driver *Driver) ClipboardHTML() string { return driver.system.clipboardHTML }

func driverSetClipboardFiles(paths []string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedWrite(func(services *HostedServices) func([]string) error { return services.SetClipboardFiles }, paths)
	}
	system.driver.SetClipboardFiles(paths)
	return nil, true
}

// driverSetClipboardImage answers the image copy of a driver-backed run: the
// driver's private clipboard holds the PNG and loses its text, html, files and
// rectangular marker, as the system clipboard takes the same copy. A PNG the
// driver refuses, one above the cap, replaces nothing and reports its error.
func driverSetClipboardImage(png []byte) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedWrite(func(services *HostedServices) func([]byte) error { return services.SetClipboardImage }, png)
	}
	return system.driver.SetClipboardImage(png), true
}

// driverStartFileDrag answers a drag of files out of a driver-backed run: the
// driver records what the application asked and takes the effect a folder window
// takes, with no native drag and no pointer to move.
func driverStartFileDrag(paths []string, allowed platform.DragEffect) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return ErrUnsupported, hostedServices.Load() != nil // a drag starts from the showing window
	}
	if err := system.driver.pressHandler(); err != nil {
		return err, true
	}
	taken := platform.DragEffectOf(allowed, platform.DragEffect(platform.DropEffect(true, uint32(allowed))))
	system.dragFiles, system.dragAllowed, system.dragTaken = append([]string(nil), paths...), allowed, taken
	return nil, true
}

// driverStartFilePromiseDrag answers a drag of promised files out of a
// driver-backed run: the driver records the promises and leaves each Open and
// List to the test, which plays the target and asks for what it wants.
func driverStartFilePromiseDrag(files []FilePromise) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return ErrUnsupported, hostedServices.Load() != nil // a drag starts from the showing window
	}
	if err := system.driver.pressHandler(); err != nil {
		return err, true
	}
	system.dragPromises = append([]FilePromise(nil), files...)
	return nil, true
}

// errDragNotFromPress refuses a drag out of the window that no press is
// starting. Every platform hands the drag the press being handled (macOS the
// mouse-down or mouse-dragged event, Windows the button DoDragDrop watches, X11
// the pointer grab), so a call from a paint, an effect or a timer has nothing to
// take over; the driver refuses it as macOS does, so a test catches it.
var errDragNotFromPress = errors.New("app: a drag out of the window starts in the handler of the press, or of a move with the button held, that drags (DragState.OnMove)")

// pressHandler reports whether the application is handling the driver's press,
// or a move while its button is held, as a drag out of the window requires.
func (driver *Driver) pressHandler() error {
	p := driver.painter
	if p == nil || !p.handlingPointer {
		return errDragNotFromPress
	}
	switch p.handlingKind {
	case gfx.PointerDown:
		return nil
	case gfx.PointerMove:
		if driver.buttonHeld {
			return nil
		}
	}
	return errDragNotFromPress
}

// DraggedPromises is the promises the application last asked to drag out of the
// driver's window. The slice is the driver's own; do not modify it. The content
// is still the application's to produce: Open and List behave as they would for
// a real target.
func (driver *Driver) DraggedPromises() []FilePromise {
	return driver.system.dragPromises
}

// DraggedFiles is the files the application last asked to drag out of the
// driver's window, and the effect the driver's target took from them. That
// target behaves like a folder window: it takes a copy when the application
// offers one, then a link, then a move, and takes nothing when the application
// offers nothing or the drag ends without a drop. The slice is the driver's own;
// do not modify it.
func (driver *Driver) DraggedFiles() ([]string, FileDragEffect) {
	return driver.system.dragFiles, driver.system.dragTaken
}

// driverSetClipboardHTML answers the rich copy of a driver-backed run: the
// driver's private clipboard holds html beside alt as its text, the shape the
// native paste paths already read, and anything else copied clears both.
func driverSetClipboardHTML(html, alt string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		services := hostedServices.Load()
		if services == nil {
			return nil, false
		}
		if services.SetClipboardHTML == nil {
			return ErrUnsupported, true
		}
		return services.SetClipboardHTML(html, alt), true
	}
	system.driver.SetClipboardHTML(html, alt)
	return nil, true
}

// driverSetPrimarySelection and driverPrimarySelection are the primary selection of a driver-backed
// run, which exists where the real one does, on Linux.
func driverSetPrimarySelection(value string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	if runtime.GOOS != "linux" {
		return ErrUnsupported, true
	}
	system.primary = value
	return nil, true
}

func driverPrimarySelection() (string, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return "", nil, false
	}
	if runtime.GOOS != "linux" {
		return "", ErrUnsupported, true
	}
	return system.primary, nil, true
}

// driverSecrets is the secret store of every driver-backed run: in memory, shared,
// and gone with the process, so a headless run never touches the user's keychain.
var driverSecrets struct {
	sync.Mutex
	values map[[2]string][]byte
}

func driverStoreSecret(service, account string, secret []byte) (error, bool) {
	if activeDriverSystem.Load() == nil {
		return nil, false
	}
	driverSecrets.Lock()
	defer driverSecrets.Unlock()
	if driverSecrets.values == nil {
		driverSecrets.values = make(map[[2]string][]byte)
	}
	driverSecrets.values[[2]string{service, account}] = append([]byte(nil), secret...)
	return nil, true
}

func driverLoadSecret(service, account string) ([]byte, error, bool) {
	if activeDriverSystem.Load() == nil {
		return nil, nil, false
	}
	driverSecrets.Lock()
	defer driverSecrets.Unlock()
	secret, ok := driverSecrets.values[[2]string{service, account}]
	if !ok {
		return nil, ErrSecretNotFound, true
	}
	return append([]byte(nil), secret...), nil, true
}

// driverLoadSecretIfUnlocked is driverLoadSecret: the in-memory store is always
// available and never locked.
func driverLoadSecretIfUnlocked(service, account string) ([]byte, error, bool) {
	return driverLoadSecret(service, account)
}

func driverDeleteSecret(service, account string) (error, bool) {
	if activeDriverSystem.Load() == nil {
		return nil, false
	}
	driverSecrets.Lock()
	defer driverSecrets.Unlock()
	delete(driverSecrets.values, [2]string{service, account})
	return nil, true
}

// driverPreventSleep answers PreventSleep in a driver-backed run: it records the
// request instead of asking the real system, so a headless test neither needs
// nor disturbs the machine's power state.
func driverPreventSleep(reason string) (func(), error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, nil, false
	}
	system.sleepMu.Lock()
	if system.sleep == nil {
		system.sleep = make(map[string]int)
	}
	system.sleep[reason]++
	system.sleepMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			system.sleepMu.Lock()
			system.sleep[reason]--
			if system.sleep[reason] <= 0 {
				delete(system.sleep, reason)
			}
			system.sleepMu.Unlock()
		})
	}, nil, true
}

// driverStartElevated answers StartElevated in a driver-backed run: it records
// the request instead of asking the system for administrator rights, so a
// headless test neither shows a consent prompt nor starts a second program.
func driverStartElevated(args []string) (bool, error) {
	system := activeDriverSystem.Load()
	if system == nil {
		return false, nil
	}
	system.elevatedMu.Lock()
	defer system.elevatedMu.Unlock()
	system.elevatedStarts = append(system.elevatedStarts, append([]string(nil), args...))
	return true, system.elevatedResult
}

// ElevatedStarts returns the command lines the application asked StartElevated
// to start in this driver-backed run, in order.
func (driver *Driver) ElevatedStarts() [][]string {
	driver.system.elevatedMu.Lock()
	defer driver.system.elevatedMu.Unlock()
	starts := make([][]string, len(driver.system.elevatedStarts))
	for index, args := range driver.system.elevatedStarts {
		starts[index] = append([]string(nil), args...)
	}
	return starts
}

// SetElevatedStartResult makes StartElevated answer err from now on (nil, the
// default, is a started program; ErrElevationDeclined is a refused prompt), so
// a test can see how the application treats a refusal.
func (driver *Driver) SetElevatedStartResult(err error) {
	driver.system.elevatedMu.Lock()
	driver.system.elevatedResult = err
	driver.system.elevatedMu.Unlock()
}

// AwakeReasons returns the sleep-prevention reasons a driver-backed run holds,
// sorted, so a test can see what the application asked to keep awake.
func (driver *Driver) AwakeReasons() []string {
	driver.system.sleepMu.Lock()
	defer driver.system.sleepMu.Unlock()
	reasons := make([]string, 0, len(driver.system.sleep))
	for reason := range driver.system.sleep {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	return reasons
}

func driverSendNotification(notification Notification) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.notificationMu.Lock()
	system.driver.notifications = append(system.driver.notifications, notification)
	system.driver.notificationMu.Unlock()
	return nil, true
}

// Notifications returns the notifications the application sent in this
// driver-backed run, in order. A Driver has no notification center, so sending
// one records it instead of showing it.
func (driver *Driver) Notifications() []Notification {
	driver.notificationMu.Lock()
	defer driver.notificationMu.Unlock()
	return append([]Notification(nil), driver.notifications...)
}

func driverOpenURL(target string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.openedURL = target
	system.driver.hasOpenedURL = true
	return nil, true
}

// SetSchemeHandlers declares which custom URL schemes have a registered
// application for the rest of this driver's life, replacing the previous
// declaration; the default is none. SchemeHandlerAvailable answers from it, so a
// run does not depend on what the machine under test has installed.
func (driver *Driver) SetSchemeHandlers(schemes ...string) {
	driver.system.schemes = append(driver.system.schemes[:0], schemes...)
}

func driverSchemeHandler(scheme string) (available, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return false, false
	}
	for _, registered := range system.schemes {
		if registered == scheme {
			return true, true
		}
	}
	return false, true
}

// SetSchemeRoute declares which application this run routes a custom URL scheme
// to, so DefaultSchemeRoute answers from it instead of the machine under test.
// A route with an empty Handler marks the scheme unregistered.
func (driver *Driver) SetSchemeRoute(scheme string, route SchemeRoute) {
	system := &driver.system
	if system.schemeRoutes == nil {
		system.schemeRoutes = make(map[string]SchemeRoute)
	}
	system.schemeRoutes[scheme] = route
}

// driverSchemeRoute answers DefaultSchemeRoute in a driver-backed run.
func driverSchemeRoute(scheme string) (SchemeRoute, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return SchemeRoute{}, false
	}
	return system.schemeRoutes[scheme], true
}

// driverClaimScheme routes the scheme to this driver, as claiming the scheme in
// the application's name would.
func driverClaimScheme(scheme string) (err error, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	if system.schemeRoutes == nil {
		system.schemeRoutes = make(map[string]SchemeRoute)
	}
	if system.priorSchemeRoutes == nil {
		system.priorSchemeRoutes = make(map[string]SchemeRoute)
	}
	if existing, ok := system.schemeRoutes[scheme]; ok && !existing.ThisApp {
		system.priorSchemeRoutes[scheme] = existing
	} else {
		delete(system.priorSchemeRoutes, scheme)
	}
	system.schemeRoutes[scheme] = SchemeRoute{Handler: "driver", ThisApp: true}
	return nil, true
}

// driverReleaseScheme restores previous, or clears this driver's claim when
// previous is empty.
func driverReleaseScheme(scheme, previous string) (err error, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	if system.schemeRoutes == nil {
		system.schemeRoutes = make(map[string]SchemeRoute)
	}
	if previous == "" {
		delete(system.schemeRoutes, scheme)
		delete(system.priorSchemeRoutes, scheme)
		return nil, true
	}
	if prior, ok := system.priorSchemeRoutes[scheme]; ok && (prior.Association == previous || prior.Handler == previous) {
		system.schemeRoutes[scheme] = prior
		delete(system.priorSchemeRoutes, scheme)
		return nil, true
	}
	system.schemeRoutes[scheme] = SchemeRoute{Handler: previous, Association: previous}
	return nil, true
}

// driverOpenSchemeSettings records OpenSchemeSettings in a driver-backed run.
func driverOpenSchemeSettings(scheme string) (err error, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.openedSchemeSettings = scheme
	system.driver.hasOpenedSchemeSettings = true
	return nil, true
}

func driverOpenPath(path string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.openedPath = path
	system.driver.hasOpenedPath = true
	return nil, true
}

func driverAddRecentDocument(path string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		if nonNativeSystemUsed.Load() && hostedServices.Load() == nil {
			return fmt.Errorf("app: recent documents need an active headless driver: %w", ErrUnsupported), true
		}
		return nil, false
	}
	system.recentMu.Lock()
	system.recentDocument, system.hasRecentDocument = path, true
	system.recentMu.Unlock()
	return nil, true
}

// LastRecentDocument is the document this driver recorded for desktop history;
// driver-backed runs never alter the user's real system history.
func (driver *Driver) LastRecentDocument() (string, bool) {
	driver.system.recentMu.Lock()
	defer driver.system.recentMu.Unlock()
	return driver.system.recentDocument, driver.system.hasRecentDocument
}

func driverRevealPath(path string) (error, bool) {
	if activeDriverSystem.Load() == nil {
		if nonNativeSystemUsed.Load() && hostedServices.Load() == nil {
			return fmt.Errorf("app: reveal needs an active headless driver: %w", ErrUnsupported), true
		}
		return nil, false
	}
	revealedPaths.Lock()
	revealedPaths.path, revealedPaths.ok = path, true
	revealedPaths.Unlock()
	return nil, true
}

func driverMoveToTrash(path string) (bool, error) {
	if activeDriverSystem.Load() == nil {
		if nonNativeSystemUsed.Load() {
			return true, fmt.Errorf("app: trash needs an active headless driver: %w", ErrUnsupported)
		}
		return false, nil
	}
	trashedPaths.Lock()
	trashedPaths.path, trashedPaths.ok = path, true
	trashedPaths.Unlock()
	return true, nil
}

// LastTrashedPath returns the most recent MoveToTrash request in this
// driver-backed run, which recorded it and moved nothing. Like the trash itself
// it is process-wide, so every window of the run observes the same request.
func (driver *Driver) LastTrashedPath() (string, bool) {
	trashedPaths.Lock()
	defer trashedPaths.Unlock()
	return trashedPaths.path, trashedPaths.ok
}

// LastRevealedPath returns the most recent system-wide RevealPath request in
// this driver-backed run. The native file manager is a process-wide action, so
// all windows of the run observe the same request. Background calls are safe.
func (driver *Driver) LastRevealedPath() (string, bool) {
	revealedPaths.Lock()
	defer revealedPaths.Unlock()
	return revealedPaths.path, revealedPaths.ok
}

func driverOpenWith(executable, path string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.openedWith = [2]string{executable, path}
	system.driver.hasOpenedWith = true
	return nil, true
}

func driverOpenInBrowser(path string) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	system.driver.openedInBrowser = path
	system.driver.hasOpenedInBrowser = true
	return nil, true
}

func driverOpenFiles(options OpenFileOptions) ([]string, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedChoose(func(services *HostedServices) func(OpenFileOptions) ([]string, error) { return services.OpenFiles }, options)
	}
	paths, err := system.driver.openFiles(options)
	return paths, err, true
}

func driverOpenDirectories(options OpenDirectoryOptions) ([]string, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedChoose(func(services *HostedServices) func(OpenDirectoryOptions) ([]string, error) {
			return services.OpenDirectories
		}, options)
	}
	paths, err := system.driver.openDirectories(options)
	return paths, err, true
}

func driverSaveFile(options SaveFileOptions) (string, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedChoose(func(services *HostedServices) func(SaveFileOptions) (string, error) { return services.SaveFile }, options)
	}
	path, err := system.driver.saveFile(options)
	return path, err, true
}

func driverSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		// The panel belongs to another process's window, which offers no checkbox.
		return SaveFileSelection{}, ErrUnsupported, hostedServices.Load() != nil
	}
	result, err := system.driver.saveFileWithCheckbox(options, checkbox)
	return result, err, true
}

func (driver *Driver) registerSystem() error {
	driver.system.driver = driver
	nonNativeSystemUsed.Store(true)
	driverSystems.Lock()
	if len(driverSystems.values) == 0 {
		revealedPaths.Lock()
		revealedPaths.path, revealedPaths.ok = "", false
		revealedPaths.Unlock()
		trashedPaths.Lock()
		trashedPaths.path, trashedPaths.ok = "", false
		trashedPaths.Unlock()
	}
	driverSystems.values = append(driverSystems.values, &driver.system)
	driverSystems.Unlock()
	activeDriverSystem.Store(&driver.system)
	return nil
}

func (driver *Driver) unregisterSystem() {
	driver.system.globalMu.Lock()
	driver.system.globalBindings = nil
	driver.system.globalMu.Unlock()
	driverSystems.Lock()
	for index, system := range driverSystems.values {
		if system == &driver.system {
			copy(driverSystems.values[index:], driverSystems.values[index+1:])
			driverSystems.values[len(driverSystems.values)-1] = nil
			driverSystems.values = driverSystems.values[:len(driverSystems.values)-1]
			break
		}
	}
	if activeDriverSystem.Load() == &driver.system {
		if len(driverSystems.values) == 0 {
			activeDriverSystem.Store(nil)
		} else {
			activeDriverSystem.Store(driverSystems.values[len(driverSystems.values)-1])
		}
	}
	driverSystems.Unlock()
}

func (driver *Driver) activateSystem() {
	if driver.hosted {
		return
	}
	activeDriverSystem.Store(&driver.system)
}

// QueueOpenFiles queues the result returned by the next OpenFiles call made
// while driver is active. Paths are copied so the queued response does not
// depend on caller-owned slice storage.
func (driver *Driver) QueueOpenFiles(paths []string, err error) error {
	if err == nil && len(paths) == 0 {
		return fmt.Errorf("app: queued open-file paths are empty")
	}
	for _, path := range paths {
		if path == "" {
			return fmt.Errorf("app: queued open-file path is empty")
		}
	}
	if driver.openFilesCount == len(driver.openFilesResponses) {
		return fmt.Errorf("app: open-files response queue is full")
	}
	index := (driver.openFilesHead + driver.openFilesCount) % len(driver.openFilesResponses)
	driver.openFilesResponses[index] = driverOpenPathsResponse{paths: append([]string(nil), paths...), err: err}
	driver.openFilesCount++
	return nil
}

// LastOpenFilesRequest returns the most recent OpenFiles options observed by
// driver. The returned Filters slice is borrowed from the application call.
func (driver *Driver) LastOpenFilesRequest() (OpenFileOptions, bool) {
	return driver.lastOpenFilesRequest, driver.hasOpenFilesRequest
}

func (driver *Driver) openFiles(options OpenFileOptions) ([]string, error) {
	driver.lastOpenFilesRequest = options
	driver.hasOpenFilesRequest = true
	if driver.openFilesCount == 0 {
		return nil, ErrNoDriverResponse
	}
	response := driver.openFilesResponses[driver.openFilesHead]
	driver.openFilesResponses[driver.openFilesHead] = driverOpenPathsResponse{}
	driver.openFilesHead = (driver.openFilesHead + 1) % len(driver.openFilesResponses)
	driver.openFilesCount--
	return response.paths, response.err
}

// QueueOpenDirectory queues the result returned by the next OpenDirectory
// call made while driver is active.
func (driver *Driver) QueueOpenDirectory(path string, err error) error {
	if path == "" {
		return driver.QueueOpenDirectories(nil, err)
	}
	return driver.QueueOpenDirectories([]string{path}, err)
}

// QueueOpenDirectories queues a directory picker result and copies the paths.
func (driver *Driver) QueueOpenDirectories(paths []string, err error) error {
	if err == nil && len(paths) == 0 {
		return fmt.Errorf("app: queued open-directory paths are empty")
	}
	for _, path := range paths {
		if path == "" {
			return fmt.Errorf("app: queued open-directory path is empty")
		}
	}
	if driver.openDirectoryCount == len(driver.openDirectoryResponses) {
		return fmt.Errorf("app: open-directory response queue is full")
	}
	index := (driver.openDirectoryHead + driver.openDirectoryCount) % len(driver.openDirectoryResponses)
	driver.openDirectoryResponses[index] = driverOpenPathsResponse{paths: append([]string(nil), paths...), err: err}
	driver.openDirectoryCount++
	return nil
}

// LastOpenDirectoryRequest returns the most recent OpenDirectory options
// observed by driver.
func (driver *Driver) LastOpenDirectoryRequest() (OpenDirectoryOptions, bool) {
	return driver.lastOpenDirectoryRequest, driver.hasOpenDirectoryRequest
}

func (driver *Driver) openDirectories(options OpenDirectoryOptions) ([]string, error) {
	driver.lastOpenDirectoryRequest = options
	driver.hasOpenDirectoryRequest = true
	if driver.openDirectoryCount == 0 {
		return nil, ErrNoDriverResponse
	}
	response := driver.openDirectoryResponses[driver.openDirectoryHead]
	driver.openDirectoryResponses[driver.openDirectoryHead] = driverOpenPathsResponse{}
	driver.openDirectoryHead = (driver.openDirectoryHead + 1) % len(driver.openDirectoryResponses)
	driver.openDirectoryCount--
	return response.paths, response.err
}

// QueueSaveFile queues the result returned by the next SaveFile call made
// while driver is active. It lets headless tools exercise native file-save
// workflows without opening an operating-system dialog.
func (driver *Driver) QueueSaveFile(path string, err error) error {
	if err == nil && path == "" {
		return fmt.Errorf("app: queued save path is empty")
	}
	if driver.saveFileCount == len(driver.saveFileResponses) {
		return fmt.Errorf("app: save-file response queue is full")
	}
	index := (driver.saveFileHead + driver.saveFileCount) % len(driver.saveFileResponses)
	driver.saveFileResponses[index] = driverSaveFileResponse{path: path, err: err}
	driver.saveFileCount++
	return nil
}

// QueueSaveFileWithCheckbox queues the response to the next SaveFileWithCheckbox
// call, including the final checkbox state.
func (driver *Driver) QueueSaveFileWithCheckbox(path string, checked bool, err error) error {
	if err == nil && path == "" {
		return fmt.Errorf("app: queued save path is empty")
	}
	if driver.saveFileCount == len(driver.saveFileResponses) {
		return fmt.Errorf("app: save-file response queue is full")
	}
	index := (driver.saveFileHead + driver.saveFileCount) % len(driver.saveFileResponses)
	driver.saveFileResponses[index] = driverSaveFileResponse{path: path, checked: checked, withCheckbox: true, err: err}
	driver.saveFileCount++
	return nil
}

// LastSaveFileCheckboxRequest reports the most recent SaveFileWithCheckbox
// request; the bool is false when none has been made.
func (driver *Driver) LastSaveFileCheckboxRequest() (SaveFileOptions, SaveFileCheckbox, bool) {
	return driver.lastSaveFileRequest, driver.lastSaveFileCheckbox, driver.hasSaveFileCheckbox
}

func (driver *Driver) saveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
	driver.lastSaveFileCheckbox, driver.hasSaveFileCheckbox = checkbox, true
	if driver.saveFileCount == 0 || !driver.saveFileResponses[driver.saveFileHead].withCheckbox {
		driver.lastSaveFileRequest, driver.hasSaveFileRequest = options, true
		return SaveFileSelection{}, ErrNoDriverResponse
	}
	response := driver.takeSaveFileResponse(options)
	if response.err != nil {
		return SaveFileSelection{}, response.err
	}
	return SaveFileSelection{Path: response.path, Checked: response.checked}, nil
}

// LastSaveFileRequest returns the most recent SaveFile options observed by
// driver. The returned Filters slice is borrowed from the application call.
func (driver *Driver) LastSaveFileRequest() (SaveFileOptions, bool) {
	return driver.lastSaveFileRequest, driver.hasSaveFileRequest
}

func (driver *Driver) saveFile(options SaveFileOptions) (string, error) {
	if driver.saveFileCount > 0 && driver.saveFileResponses[driver.saveFileHead].withCheckbox {
		driver.lastSaveFileRequest, driver.hasSaveFileRequest = options, true
		return "", ErrNoDriverResponse
	}
	response := driver.takeSaveFileResponse(options)
	return response.path, response.err
}

func (driver *Driver) takeSaveFileResponse(options SaveFileOptions) driverSaveFileResponse {
	driver.lastSaveFileRequest = options
	driver.hasSaveFileRequest = true
	if driver.saveFileCount == 0 {
		return driverSaveFileResponse{err: ErrNoDriverResponse}
	}
	response := driver.saveFileResponses[driver.saveFileHead]
	driver.saveFileResponses[driver.saveFileHead] = driverSaveFileResponse{}
	driver.saveFileHead = (driver.saveFileHead + 1) % len(driver.saveFileResponses)
	driver.saveFileCount--
	return response
}

// driverClipboardImage answers the clipboard-image reads of a driver-backed
// run from the driver's private clipboard.
func driverClipboardImage() (png []byte, err error, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedRead(func(services *HostedServices) func() ([]byte, error) { return services.ClipboardImage })
	}
	if len(system.clipboardImage) == 0 {
		return nil, ErrNoImage, true
	}
	return system.clipboardImage, nil, true
}

// SetClipboardImage replaces the driver's private clipboard with a PNG image,
// as another application copying a picture would. The text it held is gone, as
// on a real clipboard. The bytes are copied. A nil or empty png empties the
// clipboard of images. The image must be a PNG within MaxClipboardImageBytes.
func (driver *Driver) SetClipboardImage(png []byte) error {
	driver.releaseClipboardPromises()
	if len(png) == 0 {
		driver.clipboardGeneration++
		driver.system.clipboardImage = nil
		driver.clipboardSensitive = false
		return nil
	}
	if err := platform.CheckClipboardPNG(png); err != nil {
		return err
	}
	driver.clipboardGeneration++
	driver.system.clipboardImage = append([]byte(nil), png...)
	driver.system.clipboardFiles = nil
	driver.clipboard, driver.system.clipboardHTML = "", ""
	driver.clipboardRectangular = false
	driver.clipboardSensitive = false
	return nil
}

// ClipboardImage returns the PNG the driver's private clipboard holds, or nil.
// The slice is the driver's own; do not modify it.
func (driver *Driver) ClipboardImage() []byte { return driver.system.clipboardImage }

// driverClipboardFiles answers the clipboard-file reads of a driver-backed run
// from the driver's private clipboard.
func driverClipboardFiles() (paths []string, err error, handled bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return hostedRead(func(services *HostedServices) func() ([]string, error) { return services.ClipboardFiles })
	}
	if len(system.clipboardFiles) == 0 {
		return nil, ErrNoFiles, true
	}
	return append([]string(nil), system.clipboardFiles...), nil, true
}

// SetClipboardFiles replaces the driver's private clipboard with copied files,
// as a file manager would. Like Finder and Explorer it keeps the files' names
// as the clipboard's text, so a reader that asks for text first sees why files
// are asked for first; the image it held is gone. The paths are copied and cut
// at MaxClipboardFiles. No paths empties the clipboard of files.
func (driver *Driver) SetClipboardFiles(paths []string) {
	driver.releaseClipboardPromises()
	driver.clipboardGeneration++
	driver.clipboardSensitive = false
	if len(paths) == 0 {
		driver.system.clipboardFiles = nil
		return
	}
	paths = paths[:min(len(paths), MaxClipboardFiles)]
	driver.system.clipboardFiles = append([]string(nil), paths...)
	driver.system.clipboardImage = nil
	names := make([]byte, 0, 64)
	for index, path := range paths {
		if index > 0 {
			names = append(names, '\n')
		}
		names = append(names, filepath.Base(path)...)
	}
	driver.clipboard, driver.system.clipboardHTML = string(names), ""
	driver.clipboardRectangular = false
}

// driverSetClipboardFilePromises answers a driver-backed run's promise write
// from the driver's private clipboard: the promises are recorded, so a test can
// read them back and act as the paste, and the previous ones are released.
func driverSetClipboardFilePromises(files []FilePromise, released func()) (error, bool) {
	system := activeDriverSystem.Load()
	if system == nil {
		return nil, false
	}
	driver := system.driver
	driver.releaseClipboardPromises()
	driver.clipboardGeneration++
	system.clipboardPromises = append([]FilePromise(nil), files...)
	system.promiseReleased = released
	driver.clipboard, driver.system.clipboardHTML = "", ""
	driver.system.clipboardImage, driver.system.clipboardFiles = nil, nil
	driver.clipboardRectangular = false
	driver.clipboardSensitive = false
	return nil, true
}

// SetClipboardFilePromises replaces the driver's private clipboard with files
// the application produces on demand, as another application promising them
// would. The previous content, and the release callback of a previous promise,
// are gone. The slice is copied.
func (driver *Driver) SetClipboardFilePromises(files []FilePromise) {
	driver.releaseClipboardPromises()
	driver.clipboardGeneration++
	driver.system.clipboardPromises = append([]FilePromise(nil), files...)
	driver.clipboard, driver.system.clipboardHTML = "", ""
	driver.system.clipboardImage, driver.system.clipboardFiles = nil, nil
	driver.clipboardRectangular = false
	driver.clipboardSensitive = false
}

// ClipboardFilePromises is the promises the driver's private clipboard holds,
// when the last copy promised files instead of naming paths. The content is
// still the application's to produce: Open and List behave as they would for a
// real paste.
func (driver *Driver) ClipboardFilePromises() []FilePromise {
	return driver.system.clipboardPromises
}

// releaseClipboardPromises drops the promised files and runs their release
// callback, as replacing the clipboard does.
func (driver *Driver) releaseClipboardPromises() {
	released := driver.system.promiseReleased
	driver.system.promiseReleased = nil
	driver.system.clipboardPromises = nil
	if released != nil {
		released()
	}
}
