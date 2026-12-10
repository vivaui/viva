package windows

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

// Web pages inside the window (ADR 0064): WebView2, one controller per page, each in a child
// window of its own over the window's swap chain. A page gives way where Viva draws over it: the
// child window's region (SetWindowRgn) leaves those parts out, so Viva's picture shows and Viva
// gets the pointer there (platform.NativeCuts).

const (
	wmWebReady     = 32790
	wmWebAnswer    = 32791
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000
	wsChild        = 0x40000000
	wsClipSibs     = 0x04000000
	wsClipKids     = 0x02000000
	swpNoActive    = 0x0010
	swpShow        = 0x0040
	rgnDiff        = 4
	rgnOr          = 2
)

var (
	webGDI             = systemDLL("gdi32.dll")
	createRectRgn      = webGDI.NewProc("CreateRectRgn")
	createRoundRectRgn = webGDI.NewProc("CreateRoundRectRgn")
	combineRgn         = webGDI.NewProc("CombineRgn")
	setWindowRgn       = user.NewProc("SetWindowRgn")
	getParent          = user.NewProc("GetParent")
	webHostClass       = "VivaWebHost"
	webHostRegister    sync.Once

	shGetKnownFolderPath = shell.NewProc("SHGetKnownFolderPath")

	// ephemeralProfiles numbers the profiles of ephemeral pages. WebView2 derives the off-the-record
	// profile of an InPrivate page from the regular profile of the same name, so pages that share
	// the default name share cookies, localStorage and IndexedDB; a name of its own per page keeps
	// them apart, and the process id keeps two instances of the application apart, which share the
	// user data folder and so one browser process. Every name formed is far under the 64 characters
	// WebView2 accepts.
	ephemeralProfiles atomic.Uint32
)

// webAnswer is an asynchronous scheme request the runtime is holding open with a deferral, and the
// answer the application gave, which the UI thread turns into the runtime's response.
type webAnswer struct {
	page     *windowsWeb
	args     uintptr
	deferral uintptr
	response platform.WebResponse
	answered bool
}

var (
	webAnswersMu  sync.Mutex
	webAnswers    = map[uintptr]*webAnswer{}
	webAnswerNext uintptr
)

// folderIDDownloads is FOLDERID_Downloads, the known folder the user keeps downloads in.
var folderIDDownloads = guid{0x374de290, 0x123f, 0x4565, [8]byte{0x91, 0x64, 0x39, 0xc4, 0x92, 0x5e, 0x46, 0x7b}}

// interfaceWebView4 is IID_ICoreWebView2_4: the interface that adds DownloadStarting to the view.
var interfaceWebView4 = guid{0x20d02d59, 0x6df2, 0x42dc, [8]byte{0xbd, 0x06, 0xf9, 0x8a, 0x69, 0x4b, 0x13, 0x02}}

// webHost is the pages of one window.
type webHost struct {
	state *windowState
	pages map[uint32]*windowsWeb
	rects []platform.NativeView
	cuts  []gfx.Rect
}

// windowsWeb is one page.
type windowsWeb struct {
	host   *webHost
	id     uint32
	config platform.WebViewConfig
	window uintptr // the child window the controller lives in
	// environment is the runtime's browser the page is in, held until the page closes.
	environment *webEnvironment
	// controller and view exist once the runtime has made them; until then actions queue.
	controller, view uintptr
	queued           []func()
	closed           bool
	// device is where the child window is, and cutsSet the region it was last given.
	device  rect
	cutsSet []gfx.Rect
	shown   bool
	// covers are windows over the page that take the pointer for Viva where something Viva handles
	// lies over it without being drawn; they pass what they get to the window.
	covers   []uintptr
	coverSet []gfx.Rect
	// failure is why the runtime could not make the page as asked; returned says Open has given
	// the page to the application already, which then hears of a failure only from the report.
	failure  error
	returned bool
	// loading is a navigation the page is in the middle of. WebView2 has no property for it, so it
	// follows the events: a main frame navigation that started, until its NavigationCompleted.
	loading bool
	// processFailure is why the page's process is gone, WebProcessNoFailure while it is there,
	// which the runtime reports through ProcessFailed and a navigation that starts again clears.
	processFailure platform.WebProcessFailure
	// refused is a main frame navigation the application's Navigate cancelled. The runtime reports
	// the cancellation as the navigation's end, which the application already answered.
	refused bool
	// cancelCookies finishes any in-flight Cookies callbacks if the view closes before completion.
	cancelCookies []func()
	// appearanceApplied and appliedAppearance cache the last WebView2 profile color scheme
	// applied by this page so unrelated WM_SETTINGCHANGE broadcasts cost nothing.
	appearanceApplied bool
	appliedAppearance int32
}

func newWebHost(state *windowState, host *platform.WebHost, initial []platform.NativeView) *webHost {
	w := &webHost{state: state, pages: map[uint32]*windowsWeb{}}
	for _, view := range initial {
		view.Covers = append([]gfx.Rect(nil), view.Covers...)
		w.rects = append(w.rects, view)
	}
	host.Open = w.open
	return w
}

// userDataFolder is where the runtime keeps a page's profile: beside the other things the program
// caches for the user, under its own name.
func userDataFolder(class string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	if class == "" {
		if executable, err := os.Executable(); err == nil {
			class = strings.TrimSuffix(filepath.Base(executable), filepath.Ext(executable))
		}
	}
	folder := filepath.Join(base, class, "WebView2")
	_ = os.MkdirAll(folder, 0o700)
	return folder
}

// open is WebHost.Open.
func (w *webHost) open(config platform.WebViewConfig) (platform.WebView, error) {
	state := w.state
	if state.window == 0 {
		return nil, platform.ErrWebViewUnsupported
	}
	if w.pages[config.ID] != nil {
		return nil, fmt.Errorf("windows: a web view with id %d is already open", config.ID)
	}
	_, version, err := webViewInstall()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", platform.ErrWebViewUnsupported, err)
	}
	if (config.Ephemeral || config.Partition != "") && version != "" {
		// ICoreWebView2Environment10 and ICoreWebView2ControllerOptions first ship with Runtime 101
		// (WebView2 SDK 1.0.1210.39). The version is the one in the install folder the client library
		// was found in, so it describes the runtime that will load. An older runtime cannot make a
		// page in an off-the-record profile or in a profile of its own, so it is refused here,
		// synchronously, rather than after Open has handed a live page to the application: a runtime
		// between 96 and 100 would otherwise accept the install and only fail the QueryInterface for
		// ICoreWebView2Environment10 later. When the folder does not name a version, that
		// QueryInterface in createOptionsController is still the fallback.
		if parsed, valid := parseWebViewVersion(version); valid && !webViewVersionAtLeast(parsed, webViewEphemeralMinimum) {
			return nil, fmt.Errorf("%w: a page in a storage partition or an ephemeral page needs WebView2 Runtime 101 (SDK 1.0.1210.39) or newer, and the runtime is %s", platform.ErrWebViewUnsupported, version)
		}
	}
	webHostRegister.Do(func() {
		name := wide(webHostClass)
		cursor, _, _ := loadCursor.Call(0, 32512)
		class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Procedure: syscall.NewCallback(webHostProc), Instance: state.application.instance, Cursor: cursor, Name: name}
		registerClass.Call(uintptr(unsafe.Pointer(&class)))
	})
	window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide(webHostClass))), 0, wsChild|wsClipSibs|wsClipKids,
		0, 0, 1, 1, state.window, 0, state.application.instance, 0)
	if window == 0 {
		return nil, fmt.Errorf("windows: create the page window: %w", err)
	}
	page := &windowsWeb{host: w, id: config.ID, config: config, window: window}
	w.pages[config.ID] = page
	page.environment = withEnvironment(userDataFolder(state.config.Class), config.Proxy, func(environment uintptr, err error) {
		if page.closed {
			return
		}
		if err != nil {
			if diag.Enabled(diag.Warn) {
				diag.Report(diag.Warn, "web", "environment", "the WebView2 environment could not be created",
					diag.String("error", err.Error()))
			}
			fmt.Fprintln(os.Stderr, "windows:", err)
			return
		}
		page.createController(environment)
	})
	// The environment may answer inside withEnvironment, before the page's share of it is
	// recorded above: a page that failed there has not let go of it yet.
	if page.failure != nil {
		page.environment.leave()
		page.environment = nil
		return nil, page.failure
	}
	page.returned = true
	return page, nil
}

// controllerProfile is the WebView2 profile a page is made in: the name the controller options carry,
// whether that profile is off the record, and whether the options are needed at all. A page with
// neither a partition nor Ephemeral asks for none, and is made through the plain
// CreateCoreWebView2Controller in the default profile of the user data folder: the behaviour every
// page had before there were partitions.
func controllerProfile(config platform.WebViewConfig) (name string, inPrivate, options bool) {
	switch {
	case config.Partition != "" && config.Ephemeral:
		// The name is the partition, so pages of one partition share the off-the-record profile and
		// pages of another do not. WebView2 keeps an InPrivate profile's metadata under the user data
		// folder, but its cookies, storage and caches stay in memory.
		return config.Partition, true, true
	case config.Partition != "":
		// A profile name selects a profile of the user data folder: WebView2 keeps that profile's
		// cookies, storage and caches in a folder of its own, apart from the default profile's.
		return config.Partition, false, true
	case config.Ephemeral:
		// InPrivate belongs to the controller, not to the environment, and InPrivate alone would use
		// the default profile name, from which WebView2 derives one off-the-record profile, so every
		// ephemeral page would share one store. A name of its own per page keeps them apart, and the
		// process id keeps two instances of the application apart as well: they share the user data
		// folder, and with it one browser process, so a counter alone would name both first pages
		// alike. Every name formed is far under the 64 characters WebView2 accepts.
		return "viva-ephemeral-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatUint(uint64(ephemeralProfiles.Add(1)), 10), true, true
	}
	return "", false, false
}

// createController makes the page's controller in its window.
func (page *windowsWeb) createController(environment uintptr) {
	handler := newHandler(func(status, controller uintptr) uintptr {
		if int32(uint32(status)) < 0 || controller == 0 || page.closed {
			if page.closed && controller != 0 {
				comCall0(controller, controllerClose)
			}
			return 0
		}
		comCall0(controller, 1)
		page.controller = controller
		comCall1(controller, controllerGetWebView, uintptr(unsafe.Pointer(&page.view)))
		page.attach(environment)
		return 0
	})
	name, inPrivate, options := controllerProfile(page.config)
	if !options {
		comCall2(environment, envCreateController, page.window, handler)
		return
	}
	// A runtime too old to offer the options cannot make a page in a profile of its own, and must not
	// fall back to a controller that keeps the page's data in the default profile.
	if err := page.createOptionsController(environment, handler, name, inPrivate); err != nil {
		page.fail(err)
	}
}

// createOptionsController makes the page's controller through the options of
// ICoreWebView2Environment10 (WebView2 SDK 1.0.1210.39, Runtime 101 and newer), in the profile named,
// off the record when inPrivate is set.
func (page *windowsWeb) createOptionsController(environment, handler uintptr, name string, inPrivate bool) error {
	var environment10 uintptr
	status := comCall2(environment, 0, uintptr(unsafe.Pointer(&iidEnvironment10)), uintptr(unsafe.Pointer(&environment10)))
	if int32(uint32(status)) < 0 || environment10 == 0 {
		return fmt.Errorf("%w: a page in a storage partition or an ephemeral page needs WebView2 Runtime 101 (SDK 1.0.1210.39) or newer", platform.ErrWebViewUnsupported)
	}
	defer comCall0(environment10, 2)
	var options uintptr
	if status := comCall1(environment10, envCreateControllerOptions, uintptr(unsafe.Pointer(&options))); int32(uint32(status)) < 0 || options == 0 {
		return fmt.Errorf("windows: make the WebView2 controller options: HRESULT %#x", uint32(status))
	}
	defer comCall0(options, 2)
	profile := wide(name)
	if status := comCall1(options, optionsPutProfileName, uintptr(unsafe.Pointer(profile))); int32(uint32(status)) < 0 {
		return fmt.Errorf("windows: name the WebView2 profile %q: HRESULT %#x", name, uint32(status))
	}
	if inPrivate {
		if status := comCall1(options, optionsPutInPrivateMode, 1); int32(uint32(status)) < 0 {
			return fmt.Errorf("windows: turn on WebView2 InPrivate mode: HRESULT %#x", uint32(status))
		}
	}
	if status := comCall3(environment10, envCreateControllerWithOptions, page.window, options, handler); int32(uint32(status)) < 0 {
		return fmt.Errorf("windows: create the WebView2 controller in profile %q: HRESULT %#x", name, uint32(status))
	}
	return nil
}

// fail ends a page the runtime could not make as the application asked: a page that must keep
// nothing does not run with the shared store instead.
func (page *windowsWeb) fail(err error) {
	page.failure = err
	page.closed = true
	delete(page.host.pages, page.id)
	page.release()
	if page.returned {
		fmt.Fprintln(os.Stderr, "windows:", err)
	}
}

// attach wires the page's events and what it is given, and runs what was asked of it meanwhile.
func (page *windowsWeb) attach(environment uintptr) {
	view := page.view
	if err := page.applyUserAgentSuffix(); err != nil {
		page.fail(err)
		return
	}
	page.applyAppearance()
	var token int64
	comCall2(view, viewAddMessageReceived, newHandler(func(_, args uintptr) uintptr {
		var text uintptr
		if comCall1(args, messageTryGetString, uintptr(unsafe.Pointer(&text))) == 0 && page.config.OnMessage != nil {
			page.config.OnMessage(wideString(text))
		}
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	comCall2(view, viewAddNavStarting, newHandler(func(_, args uintptr) uintptr {
		page.navigationStarting(args, true)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	comCall2(view, viewAddFrameNavStarting, newHandler(func(_, args uintptr) uintptr {
		page.navigationStarting(args, false)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	comCall2(view, viewAddNewWindowRequested, newHandler(func(_, args uintptr) uintptr {
		page.newWindowRequested(args)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	page.addDownloadHandler()
	comCall2(view, viewAddContentLoading, newHandler(func(_, _ uintptr) uintptr {
		page.loaded(platform.WebLoadCommitted, page.sourceAddress(), platform.WebLoadNoError, "")
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	comCall2(view, viewAddNavCompleted, newHandler(func(_, args uintptr) uintptr {
		page.navigationCompleted(args)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	comCall2(view, viewAddProcessFailed, newHandler(func(_, args uintptr) uintptr {
		page.processFailed(args)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
	script := platform.WebBridgeScript
	if page.config.BridgeMainFrameOnly {
		script = platform.WebBridgeMainFrameOnlyScript
	}
	comCall2(view, viewAddScriptOnCreate, uintptr(unsafe.Pointer(wide(script))), 0)
	if scheme := page.config.Scheme; scheme != nil && scheme.Name != "" {
		comCall2(view, viewAddWebResourceReq, newHandler(func(_, args uintptr) uintptr {
			page.serve(environment, args)
			return 0
		}), uintptr(unsafe.Pointer(&token)))
		comCall2(view, viewAddResourceFilter, uintptr(unsafe.Pointer(wide("https://*."+scheme.Name+webSchemeTLD+"/*"))), resourceContextAll)
	}
	switch {
	case page.config.HTML != "":
		page.LoadHTML(page.config.HTML, page.config.BaseURL)
	case page.config.URL != "":
		page.Load(page.config.URL)
	}
	queued := page.queued
	page.queued = nil
	for _, action := range queued {
		action()
	}
	page.host.layout(page, true)
}

// do runs an action now, or when the page exists.
func (page *windowsWeb) do(action func()) {
	switch {
	case page.closed:
	case page.view == 0:
		page.queued = append(page.queued, action)
	default:
		action()
	}
}

// loaded reports a step of navigation, with the page's own scheme in the address as the
// application knows it and the title the page has at that step. code is why the navigation failed,
// when the step is the one that ends it.
func (page *windowsWeb) loaded(phase platform.WebLoadPhase, address string, code platform.WebLoadError, description string) {
	if page.closed || page.config.OnLoad == nil {
		return
	}
	page.config.OnLoad(platform.WebLoad{
		Phase: phase, URL: page.appAddress(address), Title: page.documentTitle(),
		Code: code, Description: description,
	})
}

// navigationCompleted reports the end of a navigation: the runtime's source for the address, and
// its status when the page did not load. A navigation the application refused is not reported: the
// cancellation the runtime calls its end is the answer the application gave.
func (page *windowsWeb) navigationCompleted(args uintptr) {
	page.loading = false
	if page.refused {
		page.refused = false
		return
	}
	code := platform.WebLoadNoError
	var success int32
	if args != 0 {
		comCall1(args, navigationCompletedIsSuccess, uintptr(unsafe.Pointer(&success)))
		if success == 0 {
			var status int32
			comCall1(args, navigationCompletedError, uintptr(unsafe.Pointer(&status)))
			code = platform.WebLoadErrorFromWebView2Status(status)
		}
	}
	page.loaded(platform.WebLoadFinished, page.sourceAddress(), code, "")
}

// processFailed reports a process the runtime lost. Only the page's own processes end the page: the
// browser's, which every renderer is a child of, and the renderer that draws the main frame. A
// frame's own renderer shows the runtime's error page inside that frame and the page keeps going, and
// a GPU, utility, sandbox helper or plugin process is the runtime's to start again: neither is
// reported, which is what the other engines do as well, their signals naming the web content process
// alone.
func (page *windowsWeb) processFailed(args uintptr) {
	if page.closed || args == 0 {
		return
	}
	var kind int32
	comCall1(args, processFailedKind, uintptr(unsafe.Pointer(&kind)))
	// A runtime older than ICoreWebView2ProcessFailedEventArgs2 says only the kind: -1 is the
	// platform's way of hearing that nothing was said about why.
	reason := int32(-1)
	var detailed uintptr
	if status := comCall2(args, 0, uintptr(unsafe.Pointer(&iidProcessFailedArgs2)), uintptr(unsafe.Pointer(&detailed))); status == 0 && detailed != 0 {
		comCall1(detailed, processFailedReason, uintptr(unsafe.Pointer(&reason)))
		comCall0(detailed, 2)
	}
	failure, pageProcess := platform.WebProcessFailureFromWebView2(kind, reason)
	if !pageProcess {
		return
	}
	page.processFailure, page.loading = failure, false
	if page.config.OnProcessFailed != nil {
		page.config.OnProcessFailed(failure)
	}
}

// sourceAddress is the address of the document the page has, as the runtime names it.
func (page *windowsWeb) sourceAddress() string {
	if page.view == 0 {
		return ""
	}
	var address uintptr
	comCall1(page.view, viewGetSource, uintptr(unsafe.Pointer(&address)))
	return wideString(address)
}

// documentTitle is the title the runtime has for the page's document, empty until it has one.
func (page *windowsWeb) documentTitle() string {
	if page.view == 0 {
		return ""
	}
	var title uintptr
	comCall1(page.view, viewGetDocumentTitle, uintptr(unsafe.Pointer(&title)))
	return wideString(title)
}

// appAddress is an address as the application knows it; policy and load callbacks never need
// to know how Windows represents the custom authority in an HTTPS host.
func (page *windowsWeb) appAddress(address string) string {
	if scheme := page.config.Scheme; scheme != nil {
		return appWebSchemeAddress(scheme.Name, address)
	}
	return address
}

// navigationStarting asks the application about a navigation before the request leaves. A
// refused navigation is cancelled, so the foreign document is never fetched.
func (page *windowsWeb) navigationStarting(args uintptr, mainFrame bool) {
	var address uintptr
	comCall1(args, startingGetURI, uintptr(unsafe.Pointer(&address)))
	url := wideString(address)
	allowed := page.config.Navigate == nil
	if !allowed {
		var gesture, redirect int32
		comCall1(args, startingGetUserGesture, uintptr(unsafe.Pointer(&gesture)))
		comCall1(args, startingGetRedirected, uintptr(unsafe.Pointer(&redirect)))
		allowed = page.config.Navigate(platform.WebNavigation{
			URL:         page.appAddress(url),
			MainFrame:   mainFrame,
			UserGesture: gesture != 0 && redirect == 0,
		})
	}
	if !allowed {
		comCall1(args, startingPutCancel, 1)
		if mainFrame {
			page.refused, page.loading = true, false
		}
		return
	}
	// Started is reported only for a navigation the application allows: macOS and Linux start a
	// load after their policy decision, so a refused one must not leave a Started without a
	// Committed or Finished. loaded names the address as the application knows it there too.
	if mainFrame {
		page.refused, page.loading = false, true
		// A page that loads again has a process again, so the failure of the one it lost is no
		// longer what it is.
		page.processFailure = platform.WebProcessNoFailure
		page.loaded(platform.WebLoadStarted, url, platform.WebLoadNoError, "")
	}
}

// newWindowRequested answers a window.open or target=_blank. The runtime opens its own window
// unless the request says the application handled it, so an allowed address goes to the system's
// browser and a refused or nil NewWindow opens nothing.
func (page *windowsWeb) newWindowRequested(args uintptr) {
	var address uintptr
	comCall1(args, newWindowGetURI, uintptr(unsafe.Pointer(&address)))
	url := page.appAddress(wideString(address))
	comCall1(args, newWindowPutHandled, 1)
	if page.config.NewWindow == nil || !page.config.NewWindow(url) || !platform.OpenableURL(url) {
		return
	}
	_ = OpenURL(url)
}

// addDownloadHandler watches for downloads through ICoreWebView2_4, which is where DownloadStarting
// lives. A runtime older than that cannot report one before it starts, so a download there cannot
// be refused; it is said once rather than pretended away.
func (page *windowsWeb) addDownloadHandler() {
	var extended uintptr
	if err := hresult(comCall2(page.view, 0, uintptr(unsafe.Pointer(&interfaceWebView4)), uintptr(unsafe.Pointer(&extended)))); err != nil || extended == 0 {
		if diag.Enabled(diag.Warn) {
			diag.Report(diag.Warn, "web", "download", "the WebView2 runtime cannot report downloads (ICoreWebView2_4 is missing); Download cannot refuse them")
		}
		return
	}
	defer comCall0(extended, 2)
	var token int64
	comCall2(extended, viewAddDownloadStarting, newHandler(func(_, args uintptr) uintptr {
		page.downloadStarting(args)
		return 0
	}), uintptr(unsafe.Pointer(&token)))
}

// downloadStarting asks the application about a download before the runtime writes it. When
// DownloadDestination is set, the runtime writes to a temporary sibling file and atomically
// replaces the chosen destination on completion; otherwise the file goes under a free name in the
// user's downloads folder. The runtime's own download UI is hidden either way.
func (page *windowsWeb) downloadStarting(args uintptr) {
	var operation uintptr
	if comCall1(args, downloadArgsGetOperation, uintptr(unsafe.Pointer(&operation))) != 0 || operation == 0 {
		comCall1(args, downloadArgsPutCancel, 1)
		return
	}
	defer comCall0(operation, 2)
	var address uintptr
	comCall1(operation, downloadGetURI, uintptr(unsafe.Pointer(&address)))
	url := page.appAddress(wideString(address))
	comCall1(args, downloadArgsPutHandled, 1)
	if !platform.AllowDownload(page.config, url) {
		comCall1(args, downloadArgsPutCancel, 1)
		return
	}
	suggested := ""
	var result uintptr
	if comCall1(args, downloadArgsGetResultPath, uintptr(unsafe.Pointer(&result))) == 0 && result != 0 {
		suggested = filepath.Base(wideString(result))
	}
	name := platform.DownloadFileName(suggested, url)
	var destination string
	if page.config.DownloadDestination != nil {
		finalPath, tempPath, ok := platform.PrepareDownloadDestination(page.config.DownloadDestination(url, name))
		if !ok {
			comCall1(args, downloadArgsPutCancel, 1)
			return
		}
		var stateToken int64
		var finished atomic.Bool
		stateHandler := newHandler(func(sender, _ uintptr) uintptr {
			var state uint32
			if comCall1(sender, downloadGetState, uintptr(unsafe.Pointer(&state))) != 0 {
				return 0
			}
			switch state {
			case downloadStateCompleted:
				if finished.CompareAndSwap(false, true) {
					_ = platform.CommitDownloadDestination(tempPath, finalPath)
					comCall1(sender, downloadRemoveStateChanged, uintptr(stateToken))
				}
			case downloadStateInterrupted:
				if finished.CompareAndSwap(false, true) {
					platform.CleanupDownloadTemp(tempPath)
					comCall1(sender, downloadRemoveStateChanged, uintptr(stateToken))
				}
			}
			return 0
		})
		if status := comCall2(operation, downloadAddStateChanged, stateHandler, uintptr(unsafe.Pointer(&stateToken))); int32(uint32(status)) < 0 {
			comCall1(args, downloadArgsPutCancel, 1)
			return
		}
		destination = tempPath
	} else {
		folder := downloadsFolder()
		if err := os.MkdirAll(folder, 0o700); err != nil {
			comCall1(args, downloadArgsPutCancel, 1)
			return
		}
		destination = platform.FreeDownloadPath(folder, name)
	}
	comCall1(args, downloadArgsPutResultPath, uintptr(unsafe.Pointer(wide(destination))))
}

// downloadsFolder is the user's downloads folder: the known folder, which may have been moved
// (OneDrive does), or the fallback when the system cannot name it.
func downloadsFolder() string {
	var path uintptr
	if status, _, _ := shGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&folderIDDownloads)), 0, 0, uintptr(unsafe.Pointer(&path))); status == 0 && path != 0 {
		return wideString(path) // copies and frees the task allocator's string
	}
	return platform.DownloadsFolder()
}

// serve answers the page's custom scheme through its virtual HTTPS origins. WebView2 takes a
// native custom scheme only when registered before any page exists. The virtual host keeps the
// authority, leaving the entire path available to Serve.
func (page *windowsWeb) serve(environment, args uintptr) {
	scheme := page.config.Scheme
	if scheme == nil {
		return
	}
	var request, address uintptr
	comCall1(args, resourceArgsGetRequest, uintptr(unsafe.Pointer(&request)))
	comCall1(request, resourceRequestGetURI, uintptr(unsafe.Pointer(&address)))
	comCall0(request, 2)
	path, ok := webSchemeResourcePath(scheme.Name, wideString(address))
	if !ok {
		return
	}
	if scheme.ServeAsync != nil {
		page.hold(args, path)
		return
	}
	schemeResponse, found := platform.ServeWebScheme(scheme, path)
	page.answer(environment, args, platform.AnswerWebResponse(schemeResponse, found))
}

// answer gives the runtime one response object for a request, now.
func (page *windowsWeb) answer(environment, args uintptr, answer platform.WebAnswer) {
	var stream uintptr
	if len(answer.Body) > 0 {
		stream, _, _ = createMemoryBlob.Call(uintptr(unsafe.Pointer(&answer.Body[0])), uintptr(len(answer.Body)))
	} else {
		stream, _, _ = createMemoryBlob.Call(0, 0)
	}
	var response uintptr
	comCall5(environment, envCreateResponse, stream, uintptr(answer.Status),
		uintptr(unsafe.Pointer(wide(answer.Reason))), uintptr(unsafe.Pointer(wide(answer.HeaderBlock()))),
		uintptr(unsafe.Pointer(&response)))
	if response != 0 {
		comCall1(args, resourceArgsPutResponse, response)
		comCall0(response, 2)
	}
	if stream != 0 {
		comCall0(stream, 2)
	}
}

// hold keeps the runtime waiting for an answer the application gives later, from any goroutine. The
// deferral keeps the request's arguments alive; the answer reaches the UI thread as a message to the
// page's window, which is where the runtime's objects may be touched.
func (page *windowsWeb) hold(args uintptr, path string) {
	var deferral uintptr
	comCall1(args, resourceArgsGetDeferral, uintptr(unsafe.Pointer(&deferral)))
	if deferral == 0 {
		return // the runtime will not wait, so there is nothing to answer into
	}
	webAnswersMu.Lock()
	webAnswerNext++
	id := webAnswerNext
	webAnswers[id] = &webAnswer{page: page, args: args, deferral: deferral}
	window := page.window
	webAnswersMu.Unlock()
	page.config.Scheme.ServeAsync(platform.WebRequest{Path: path}, func(response platform.WebResponse) {
		webAnswersMu.Lock()
		held := webAnswers[id]
		if held == nil || held.answered {
			webAnswersMu.Unlock()
			return
		}
		held.response, held.answered = response, true
		webAnswersMu.Unlock()
		// A closed page's window is gone, and PostMessage to it fails without doing anything.
		postMessage.Call(window, wmWebAnswer, uintptr(id), 0)
	})
}

// answerSchemeRequest completes a held request on the UI thread.
func answerSchemeRequest(id uintptr) {
	webAnswersMu.Lock()
	entry := webAnswers[id]
	delete(webAnswers, id)
	webAnswersMu.Unlock()
	if entry == nil {
		return
	}
	if entry.page.closed || entry.page.environment == nil || entry.page.environment.object == 0 {
		comCall0(entry.deferral, 2)
		return
	}
	entry.page.answer(entry.page.environment.object, entry.args, platform.AnswerWebResponse(entry.response, true))
	comCall0(entry.deferral, deferralComplete)
	comCall0(entry.deferral, 2)
}

// releaseAnswers lets go of the requests the runtime holds open for a page that is closing. An answer
// that still arrives afterwards finds no entry and is dropped.
func (page *windowsWeb) releaseAnswers() {
	webAnswersMu.Lock()
	var held []*webAnswer
	for id, entry := range webAnswers {
		if entry.page == page {
			held = append(held, entry)
			delete(webAnswers, id)
		}
	}
	webAnswersMu.Unlock()
	for _, entry := range held {
		comCall0(entry.deferral, 2)
	}
}

// webHostProc handles the answer to an asynchronous scheme request, posted to the page's own window
// from the goroutine that produced it, and passes everything else to the system.
func webHostProc(window, kind, first, second uintptr) uintptr {
	if kind == wmWebAnswer {
		answerSchemeRequest(first)
		return 0
	}
	result, _, _ := defaultWindowProc.Call(window, kind, first, second)
	return result
}

// mapAddress turns an address in the page's scheme into the one it is served at.
func (page *windowsWeb) mapAddress(address string) string {
	if scheme := page.config.Scheme; scheme != nil {
		return mapWebSchemeAddress(scheme.Name, address)
	}
	return address
}

func (page *windowsWeb) Load(address string) {
	address = page.mapAddress(address)
	page.do(func() { comCall1(page.view, viewNavigate, uintptr(unsafe.Pointer(wide(address)))) })
}

func (page *windowsWeb) LoadHTML(html, base string) {
	page.do(func() { comCall1(page.view, viewNavigateToString, uintptr(unsafe.Pointer(wide(html)))) })
}

func (page *windowsWeb) Reload()  { page.do(func() { comCall0(page.view, viewReload) }) }
func (page *windowsWeb) Back()    { page.do(func() { comCall0(page.view, viewGoBack) }) }
func (page *windowsWeb) Forward() { page.do(func() { comCall0(page.view, viewGoForward) }) }

// Title is the title of the page's current document, which the runtime keeps for the page it made:
// empty before it has one, and once the page has closed.
func (page *windowsWeb) Title() string { return page.documentTitle() }

// CanGoBack and CanGoForward ask the runtime about the page's history.
func (page *windowsWeb) CanGoBack() bool    { return page.canGo(viewGetCanGoBack) }
func (page *windowsWeb) CanGoForward() bool { return page.canGo(viewGetCanGoForward) }

func (page *windowsWeb) canGo(slot int) bool {
	if page.view == 0 {
		return false
	}
	var can int32
	comCall1(page.view, slot, uintptr(unsafe.Pointer(&can)))
	return can != 0
}

// IsLoading is the navigation the runtime is in the middle of, which this page follows from the
// events: WebView2 has no property that answers it.
func (page *windowsWeb) IsLoading() bool { return page.loading }

// ProcessFailure is why the page's process is gone, WebProcessNoFailure while it is there.
func (page *windowsWeb) ProcessFailure() platform.WebProcessFailure { return page.processFailure }

func (page *windowsWeb) Eval(script string) {
	page.do(func() { comCall2(page.view, viewExecuteScript, uintptr(unsafe.Pointer(wide(script))), 0) })
}

func (page *windowsWeb) PostMessage(text string) {
	encoded, err := json.Marshal(text)
	if err != nil {
		return
	}
	// A JSON string preserves embedded NULs across WebView2's NUL-terminated input.
	page.do(func() { comCall1(page.view, viewPostWebMessageAsJSON, uintptr(unsafe.Pointer(wide(string(encoded))))) })
}

func (page *windowsWeb) Focus() {
	page.do(func() { comCall1(page.controller, controllerMoveFocus, 0) })
}

var _ platform.WebCookies = (*windowsWeb)(nil)

func windowsCookieFromFields(name, value, domain, path string, expiresUnix float64, isSession, isHTTPOnly, isSecure bool, sameSite uint32) platform.WebCookie {
	var expires time.Time
	// WebView2 reports -1 for session cookies alongside get_IsSession == TRUE.
	if !isSession && expiresUnix >= 0 && !math.IsNaN(expiresUnix) && !math.IsInf(expiresUnix, 0) {
		sec, frac := math.Modf(expiresUnix)
		expires = time.Unix(int64(sec), int64(frac*1e9)).UTC()
	}
	kind := platform.WebCookieSameSiteNone
	switch sameSite {
	case 1:
		kind = platform.WebCookieSameSiteLax
	case 2:
		kind = platform.WebCookieSameSiteStrict
	}
	// Chromium / WebView2 prefixes domain-wide cookies with '.' and omits it for host-only cookies.
	hostOnly := domain != "" && !strings.HasPrefix(domain, ".")
	return platform.WebCookie{
		Name:     name,
		Value:    value,
		Domain:   domain,
		Path:     path,
		Expires:  expires,
		HostOnly: hostOnly,
		Secure:   isSecure,
		HTTPOnly: isHTTPOnly,
		SameSite: kind,
	}
}

// Cookies asynchronously reads HTTP cookies from this page's WebView2 profile via ICoreWebView2_2.
func (page *windowsWeb) Cookies(address string, done func([]platform.WebCookie, error)) error {
	if done == nil {
		return errors.New("windows: web cookies completion callback is required")
	}
	if page.closed {
		return platform.ErrWebViewClosed
	}
	if _, _, _, err := platform.ParseCookieFilterURL(address); err != nil {
		return err
	}
	var finishOnce sync.Once
	finish := func(cookies []platform.WebCookie, err error) {
		finishOnce.Do(func() { done(cookies, err) })
	}
	page.cancelCookies = append(page.cancelCookies, func() {
		finish(nil, platform.ErrWebViewClosed)
	})
	page.do(func() {
		if page.closed || page.view == 0 {
			finish(nil, platform.ErrWebViewClosed)
			return
		}
		var view2 uintptr
		if status := comCall2(page.view, 0, uintptr(unsafe.Pointer(&iidWebView2_2)), uintptr(unsafe.Pointer(&view2))); int32(uint32(status)) < 0 || view2 == 0 {
			finish(nil, fmt.Errorf("%w: WebView2 runtime lacks ICoreWebView2_2 cookie manager", platform.ErrWebViewUnsupported))
			return
		}
		defer comCall0(view2, 2)
		var manager uintptr
		if status := comCall1(view2, view2GetCookieManager, uintptr(unsafe.Pointer(&manager))); int32(uint32(status)) < 0 || manager == 0 {
			finish(nil, fmt.Errorf("windows: get WebView2 cookie manager: HRESULT %#x", uint32(status)))
			return
		}
		defer comCall0(manager, 2)
		handler := newHandler(func(status, list uintptr) uintptr {
			if page.closed {
				finish(nil, platform.ErrWebViewClosed)
				return 0
			}
			if int32(uint32(status)) < 0 || list == 0 {
				finish(nil, fmt.Errorf("windows: read WebView2 cookies: HRESULT %#x", uint32(status)))
				return 0
			}
			var count uint32
			if hr := comCall1(list, cookieListGetCount, uintptr(unsafe.Pointer(&count))); int32(uint32(hr)) < 0 {
				finish(nil, fmt.Errorf("windows: count WebView2 cookies: HRESULT %#x", uint32(hr)))
				return 0
			}
			cookies := make([]platform.WebCookie, 0, count)
			for index := uint32(0); index < count; index++ {
				var item uintptr
				if comCall2(list, cookieListGetValueAtIdx, uintptr(index), uintptr(unsafe.Pointer(&item))) != 0 || item == 0 {
					continue
				}
				var namePtr, valuePtr, domainPtr, pathPtr uintptr
				var expiresUnix float64
				var isHTTPOnly, isSecure, isSession int32
				var sameSite uint32
				comCall1(item, cookieGetName, uintptr(unsafe.Pointer(&namePtr)))
				comCall1(item, cookieGetValue, uintptr(unsafe.Pointer(&valuePtr)))
				comCall1(item, cookieGetDomain, uintptr(unsafe.Pointer(&domainPtr)))
				comCall1(item, cookieGetPath, uintptr(unsafe.Pointer(&pathPtr)))
				comCall1(item, cookieGetExpires, uintptr(unsafe.Pointer(&expiresUnix)))
				comCall1(item, cookieGetIsHTTPOnly, uintptr(unsafe.Pointer(&isHTTPOnly)))
				comCall1(item, cookieGetSameSite, uintptr(unsafe.Pointer(&sameSite)))
				comCall1(item, cookieGetIsSecure, uintptr(unsafe.Pointer(&isSecure)))
				comCall1(item, cookieGetIsSession, uintptr(unsafe.Pointer(&isSession)))
				comCall0(item, 2)
				cookies = append(cookies, windowsCookieFromFields(
					wideString(namePtr),
					wideString(valuePtr),
					wideString(domainPtr),
					wideString(pathPtr),
					expiresUnix,
					isSession != 0,
					isHTTPOnly != 0,
					isSecure != 0,
					sameSite,
				))
			}
			filtered, err := platform.FilterWebCookies(cookies, address, time.Now())
			finish(filtered, err)
			return 0
		})
		if status := comCall2(manager, cookieManagerGetCookies, uintptr(unsafe.Pointer(wide(address))), handler); int32(uint32(status)) < 0 {
			finish(nil, fmt.Errorf("windows: request WebView2 cookies: HRESULT %#x", uint32(status)))
		}
	})
	return nil
}

func (page *windowsWeb) Close() {
	if page.closed {
		return
	}
	page.closed = true
	page.loading = false
	cancelCookies := page.cancelCookies
	page.cancelCookies = nil
	for _, cancel := range cancelCookies {
		cancel()
	}
	delete(page.host.pages, page.id)
	page.release()
}

// release lets go of the runtime's objects and the page's window.
func (page *windowsWeb) release() {
	page.releaseAnswers()
	if page.controller != 0 {
		comCall0(page.controller, controllerClose)
		comCall0(page.view, 2)
		comCall0(page.controller, 2)
		page.controller, page.view = 0, 0
	}
	for _, cover := range page.covers {
		destroyWindow.Call(cover)
	}
	page.covers = nil
	if page.window != 0 {
		destroyWindow.Call(page.window)
		page.window = 0
	}
	if page.environment != nil {
		page.environment.leave()
		page.environment = nil
	}
}

// frame takes what a frame says about the places of the pages and puts them there.
func (w *webHost) frame(views []platform.NativeView) {
	if views != nil {
		w.rects = w.rects[:0]
		for _, view := range views {
			view.Covers = append([]gfx.Rect(nil), view.Covers...)
			w.rects = append(w.rects, view)
		}
	}
	w.layoutAll(false)
}

func (w *webHost) layoutAll(force bool) {
	for _, page := range w.pages {
		w.layout(page, force)
	}
}

// layout puts a page where the application declared it, with a hole in it for what Viva draws over it.
func (w *webHost) layout(page *windowsWeb, force bool) {
	if page.closed || page.window == 0 || page.controller == 0 {
		return
	}
	scale := w.state.scale
	view, found := platform.NativeView{}, false
	for _, candidate := range w.rects {
		if candidate.ID == page.id {
			view, found = candidate, true
			break
		}
	}
	if !found {
		if page.shown {
			for _, cover := range page.covers {
				showWindow.Call(cover, swHide)
			}
			showWindow.Call(page.window, swHide)
			comCall1(page.controller, controllerPutVisible, 0)
			page.shown = false
		}
		return
	}
	device := rect{
		Left: int32(round(view.Bounds.X * scale)), Top: int32(round(view.Bounds.Y * scale)),
		Right: int32(round((view.Bounds.X + view.Bounds.Width) * scale)), Bottom: int32(round((view.Bounds.Y + view.Bounds.Height) * scale)),
	}
	w.layoutCovers(page, view)
	w.cuts = platform.NativeCuts(view, w.state.textRectangles, w.state.textLabels, w.cuts[:0])
	if !force && page.shown && page.device == device && sameRects(page.cutsSet, w.cuts) {
		return
	}
	page.device, page.cutsSet, page.shown = device, append(page.cutsSet[:0], w.cuts...), true
	width, height := device.Right-device.Left, device.Bottom-device.Top
	setWindowPosition.Call(page.window, 0, uintptr(device.Left), uintptr(device.Top), uintptr(width), uintptr(height), swpNoActive|swpShow)
	comCall1(page.controller, controllerPutVisible, 1)
	putBounds(page.controller, rect{Right: width, Bottom: height})
	region, _, _ := createRectRgn.Call(0, 0, uintptr(width), uintptr(height))
	logicalRadius := min(max(page.config.TopCornerRadius, 0), view.Bounds.Width/2, view.Bounds.Height)
	if radius := int32(round(logicalRadius * scale)); radius > 0 {
		// Union the rounded region with a bottom rectangle to round only the top corners. The rectangle
		// starts at the top of the bottom arcs, so a radius past half the height still leaves a square bottom.
		rounded, _, _ := createRoundRectRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), uintptr(2*radius), uintptr(2*radius))
		bottom, _, _ := createRectRgn.Call(0, uintptr(min(radius, height-radius)), uintptr(width), uintptr(height))
		if rounded != 0 && bottom != 0 {
			combineRgn.Call(region, rounded, bottom, rgnOr)
		}
		if rounded != 0 {
			deleteObject.Call(rounded)
		}
		if bottom != 0 {
			deleteObject.Call(bottom)
		}
	}
	for _, cut := range w.cuts {
		left, top := int32(round((cut.X-view.Bounds.X)*scale)), int32(round((cut.Y-view.Bounds.Y)*scale))
		right, bottom := int32(round((cut.X+cut.Width-view.Bounds.X)*scale)), int32(round((cut.Y+cut.Height-view.Bounds.Y)*scale))
		part, _, _ := createRectRgn.Call(uintptr(left), uintptr(top), uintptr(right), uintptr(bottom))
		combineRgn.Call(region, region, part, rgnDiff)
		deleteObject.Call(part)
	}
	setWindowRgn.Call(page.window, region, 1) // the window owns the region now
}

// pointerOverCover reports whether the pointer is over one of the covers.
func (w *webHost) pointerOverCover() bool {
	var at point
	getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	under := windowAtPoint(at)
	for _, page := range w.pages {
		for _, cover := range page.covers {
			if cover == under {
				return true
			}
		}
	}
	return false
}

// moved puts the covers over the page again after the window moved: they are placed on the screen.
func (w *webHost) moved() {
	for _, page := range w.pages {
		page.coverSet = nil
		w.layout(page, false)
	}
}

// layoutCovers puts the windows that hand the pointer to Viva where something Viva handles, and
// draws nothing, lies over the page.
func (w *webHost) layoutCovers(page *windowsWeb, view platform.NativeView) {
	scale := w.state.scale
	w.cuts = platform.NativeCovers(view, w.cuts[:0])
	if sameRects(page.coverSet, w.cuts) {
		return
	}
	defer w.state.raiseWatermark()
	page.coverSet = append(page.coverSet[:0], w.cuts...)
	origin := point{}
	clientToScreen.Call(w.state.window, uintptr(unsafe.Pointer(&origin)))
	for i, cover := range w.cuts {
		if i == len(page.covers) {
			page.covers = append(page.covers, w.newCover())
		}
		at := rect{
			Left: int32(round(cover.X * scale)), Top: int32(round(cover.Y * scale)),
			Right: int32(round((cover.X + cover.Width) * scale)), Bottom: int32(round((cover.Y + cover.Height) * scale)),
		}
		setWindowPosition.Call(page.covers[i], 0, uintptr(at.Left+origin.X), uintptr(at.Top+origin.Y), uintptr(at.Right-at.Left), uintptr(at.Bottom-at.Top), swpNoActive|swpShow)
	}
	for _, window := range page.covers[min(len(w.cuts), len(page.covers)):] {
		showWindow.Call(window, swHide)
	}
}

var (
	coverRegister sync.Once
	coverClass    = "VivaWebCover"
	setLayered    = user.NewProc("SetLayeredWindowAttributes")
)

// newCover makes a window that is all but invisible (a layered window with an alpha of 1 in 255,
// which still takes the pointer) and hands the mouse to the window it covers.
func (w *webHost) newCover() uintptr {
	state := w.state
	coverRegister.Do(func() {
		cursor, _, _ := loadCursor.Call(0, 32512)
		class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Procedure: syscall.NewCallback(coverProc), Instance: state.application.instance, Cursor: cursor, Name: wide(coverClass)}
		registerClass.Call(uintptr(unsafe.Pointer(&class)))
	})
	// A popup the window owns, not a child: a layered child needs the program to say it runs on
	// Windows 8 or later in a manifest, which a Go program does not have unless its builder adds one.
	window, _, _ := createWindow.Call(wsExLayered|wsExNoActivate|wsExToolWindow, uintptr(unsafe.Pointer(wide(coverClass))), 0, wsPopup,
		0, 0, 1, 1, state.window, 0, state.application.instance, 0)
	if window != 0 {
		setLayered.Call(window, 0, 1, 2)
		state.raiseWatermark()
	}
	return window
}

// coverProc forwards the mouse to the window the cover is a child of, in its coordinates.
func coverProc(window, kind, first, second uintptr) uintptr {
	switch kind {
	case wmMouseMove, wmLeftDown, wmLeftUp, wmRightDown, wmRightUp, wmMiddleDown, wmMiddleUp, wmXButtonDown, wmXButtonUp:
		parent, _, _ := getParent.Call(window)
		at := point{X: int32(int16(second)), Y: int32(int16(second >> 16))}
		clientToScreen.Call(window, uintptr(unsafe.Pointer(&at)))
		screenToClient.Call(parent, uintptr(unsafe.Pointer(&at)))
		postMessage.Call(parent, kind, first, uintptr(uint16(at.X))|uintptr(uint16(at.Y))<<16)
		return 0
	case wmWheel, wmHorizontalWheel:
		parent, _, _ := getParent.Call(window) // the wheel's position is the screen's already
		postMessage.Call(parent, kind, first, second)
		return 0
	case wmErase:
		return 1
	}
	result, _, _ := defaultWindowProc.Call(window, kind, first, second)
	return result
}

func round(value float32) float32 {
	if value < 0 {
		return -round(-value)
	}
	return float32(int64(value + 0.5))
}

func sameRects(a, b []gfx.Rect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// closeAll lets go of every page when the window goes.
func (w *webHost) closeAll() {
	for _, page := range w.pages {
		page.closed = true
		page.release()
	}
	clear(w.pages)
}

var _ = syscall.Errno(0)
var _ render.Rectangle

// applyUserAgentSuffix runs before navigation, and changes only this WebView's settings.
func (page *windowsWeb) applyUserAgentSuffix() error {
	if page.config.UserAgentSuffix == "" {
		return nil
	}
	var settings uintptr
	if status := comCall1(page.view, viewGetSettings, uintptr(unsafe.Pointer(&settings))); int32(uint32(status)) < 0 || settings == 0 {
		return fmt.Errorf("windows: get WebView2 settings: HRESULT %#x", uint32(status))
	}
	defer comCall0(settings, 2)
	var extended uintptr
	if status := comCall2(settings, 0, uintptr(unsafe.Pointer(&iidSettings2)), uintptr(unsafe.Pointer(&extended))); int32(uint32(status)) < 0 || extended == 0 {
		return fmt.Errorf("%w: a user agent suffix needs ICoreWebView2Settings2", platform.ErrWebViewUnsupported)
	}
	defer comCall0(extended, 2)
	var address uintptr
	if status := comCall1(extended, settingsGetUserAgent, uintptr(unsafe.Pointer(&address))); int32(uint32(status)) < 0 || address == 0 {
		if address != 0 {
			coTaskMemFree.Call(address)
		}
		return fmt.Errorf("windows: read WebView2 user agent: HRESULT %#x", uint32(status))
	}
	value := wideString(address) + " " + page.config.UserAgentSuffix
	if status := comCall1(extended, settingsPutUserAgent, uintptr(unsafe.Pointer(wide(value)))); int32(uint32(status)) < 0 {
		return fmt.Errorf("windows: set WebView2 user agent: HRESULT %#x", uint32(status))
	}
	return nil
}
