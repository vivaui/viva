package windows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// WebView2 without WebView2Loader.dll: the loader's job is to find the installed runtime and call
// the one function its client library exports, which is done here, so nothing is shipped with
// the application. The runtime is the system's (Windows 11 has it; Windows 10 gets it with
// Edge); an application that opens no page never looks for it.
//
// Everything is COM. The runtime's objects are called through their vtables (comCall); the few
// objects it calls back are handlers made here (newHandler), which are never freed: one per
// event registration and one per request, a handful for the life of a page.

var (
	regOpenKey        = advapi.NewProc("RegOpenKeyExW")
	regQueryValue     = advapi.NewProc("RegQueryValueExW")
	regCloseKey       = advapi.NewProc("RegCloseKey")
	coTaskMemFree     = ole.NewProc("CoTaskMemFree")
	shlwapi           = systemDLL("shlwapi.dll")
	createMemoryBlob  = shlwapi.NewProc("SHCreateMemStream")
	webViewClientOnce sync.Once
)

const (
	hresultNoInterface = 0x80004002
	keyRead            = 0x20019
	keyWow6432         = 0x200
	regString          = 1
	hkeyLocalMachine   = 0x80000002
)

// errNoWebView2 says the system has no WebView2 runtime.
var errNoWebView2 = errors.New("the WebView2 runtime is not installed")

// registryString reads a string value of a key of the 32-bit view of the registry.
func registryString(root uintptr, path, name string) (string, bool) {
	subKey, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	var key uintptr
	if status, _, _ := regOpenKey.Call(root, uintptr(unsafe.Pointer(subKey)), 0, keyRead|keyWow6432, uintptr(unsafe.Pointer(&key))); status != 0 {
		return "", false
	}
	defer regCloseKey.Call(key)
	valueName, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var kind, size uint32
	if status, _, _ := regQueryValue.Call(key, uintptr(unsafe.Pointer(valueName)), 0, uintptr(unsafe.Pointer(&kind)), 0, uintptr(unsafe.Pointer(&size))); status != 0 || kind != regString || size < 2 {
		return "", false
	}
	buffer := make([]uint16, size/2+1)
	if status, _, _ := regQueryValue.Call(key, uintptr(unsafe.Pointer(valueName)), 0, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size))); status != 0 {
		return "", false
	}
	return syscall.UTF16ToString(buffer), true
}

// webViewChannels are the EdgeUpdate ClientState channels that install the WebView2 runtime, in
// the order the runtime is looked for: the stable channel first, then the preview channels.
var webViewChannels = []string{
	"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", "{2CD8A007-E189-409D-A2C8-9AF4EF3C72AA}",
	"{0D50BFEC-CD6A-4F9A-964C-C7416E3ACB10}", "{65C35B14-6C1D-4122-AC46-7148CC9D6497}",
}

// webViewInstalls are the registry views a runtime is installed in: all users, then this one.
var webViewInstalls = []uintptr{hkeyLocalMachine, hkeyCurrentUser}

// webViewInstall finds the runtime's client library and the version of the runtime it belongs to:
// the stable channel first, then the preview channels, for all users and then for this one. The
// version is read from the install folder the library was found in, so it always describes the
// runtime that will load; it is empty when that folder does not name a version, and the caller must
// then try the runtime itself rather than judge it.
func webViewInstall() (library, version string, err error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64", "386": "x86"}[runtime.GOARCH]
	if arch == "" {
		return "", "", fmt.Errorf("windows: WebView2 does not run on %s", runtime.GOARCH)
	}
	for _, channel := range webViewChannels {
		for _, root := range webViewInstalls {
			folder, ok := registryString(root, `Software\Microsoft\EdgeUpdate\ClientState\`+channel, "EBWebView")
			if !ok || folder == "" {
				continue
			}
			library := filepath.Join(folder, "EBWebView", arch, "EmbeddedBrowserWebView.dll")
			if _, err := os.Stat(library); err == nil {
				version, _ := installVersionFromFolder(folder)
				return library, version, nil
			}
		}
	}
	return "", "", errNoWebView2
}

// A handler is an object the runtime calls back. All of them share a vtable: IUnknown and one
// method, Invoke, whose arguments are whatever the event passes.
type comHandler struct {
	vtbl   *[4]uintptr
	invoke func(first, second uintptr) uintptr
}

var (
	handlerTable [4]uintptr
	handlerOnce  sync.Once
	handlerLive  []*comHandler // handlers are never freed
)

func newHandler(invoke func(first, second uintptr) uintptr) uintptr {
	handlerOnce.Do(func() {
		handlerTable[0] = syscall.NewCallback(func(this, iid, object uintptr) uintptr {
			// The runtime asks for the interfaces that tell it whether it may call from another
			// thread (IAgileObject, INoMarshal) and for marshaling; it gets neither, and calls
			// on this thread. Any other interface is the handler it was given.
			id := (*guid)(pointer(iid))
			switch {
			case id.Data1 == 0x94ea2b94 || id.Data1 == 0xecc8691b || id.Data1 == 0x00000003:
				*(*uintptr)(pointer(object)) = 0
				return hresultNoInterface
			}
			*(*uintptr)(pointer(object)) = this
			return 0
		})
		handlerTable[1] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
		handlerTable[2] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
		handlerTable[3] = syscall.NewCallback(func(this, first, second uintptr) uintptr {
			return (*comHandler)(pointer(this)).invoke(first, second)
		})
	})
	h := &comHandler{vtbl: &handlerTable, invoke: invoke}
	handlerLive = append(handlerLive, h)
	return uintptr(unsafe.Pointer(h))
}

// webEnvironment is one environment: a browser process of the runtime and its settings. Pages without
// a proxy share one for the life of the process. Each proxy has its own, since the runtime fixes a
// browser's arguments when it starts, in a folder of its own, since a folder takes one browser at a
// time; it goes when its last page closes.
type webEnvironment struct {
	key     string
	proxy   string
	slot    int // the proxy's folder under the user data folder, from 1
	pages   int
	object  uintptr
	failed  error
	started bool
	waiting []func(object uintptr, err error)
}

var webEnvironments = map[string]*webEnvironment{}

// withEnvironment calls then once the environment for proxy exists (at once if it does), on this
// thread. The caller holds the environment until it calls leave.
func withEnvironment(userData, proxy string, then func(object uintptr, err error)) *webEnvironment {
	key := userData + "\x00" + proxy
	env := webEnvironments[key]
	if env == nil {
		env = &webEnvironment{key: key, proxy: proxy}
		if proxy != "" {
			env.slot = freeProxySlot(userData)
		}
		webEnvironments[key] = env
	}
	env.pages++
	env.join(userData, then)
	return env
}

// freeProxySlot is the first proxy folder under userData that no environment here uses and no
// browser holds: one that is ending, or another process's, still has its lock file open.
func freeProxySlot(userData string) int {
	used := map[int]bool{}
	for key, env := range webEnvironments {
		if strings.HasPrefix(key, userData+"\x00") {
			used[env.slot] = true
		}
	}
	slot := 1
	for used[slot] || browserHolds(proxyFolder(userData, slot)) {
		slot++
	}
	return slot
}

func proxyFolder(userData string, slot int) string {
	return filepath.Join(userData, "Proxy"+strconv.Itoa(slot))
}

// browserHolds reports whether a running browser has the folder: it keeps its lock file open to
// itself.
func browserHolds(folder string) bool {
	name, err := syscall.UTF16PtrFromString(filepath.Join(folder, "EBWebView", "lockfile"))
	if err != nil {
		return false
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err == errorSharingViolation
	}
	syscall.CloseHandle(handle)
	return false
}

// leave lets go of the environment for one page. The last page of a proxy's environment ends it.
func (env *webEnvironment) leave() {
	env.pages--
	if env.pages > 0 || env.proxy == "" {
		return
	}
	delete(webEnvironments, env.key)
	if env.object != 0 {
		comCall0(env.object, 2)
		env.object = 0
	}
}

func (env *webEnvironment) join(userData string, then func(object uintptr, err error)) {
	switch {
	case env.object != 0 || env.failed != nil:
		then(env.object, env.failed)
		return
	case env.started:
		env.waiting = append(env.waiting, then)
		return
	}
	env.started = true
	env.waiting = append(env.waiting, then)
	finish := func(object uintptr, err error) {
		if object != 0 && env.pages == 0 && env.proxy != "" {
			comCall0(object, 2) // every page closed while it started
			object = 0
		}
		env.object, env.failed = object, err
		waiting := env.waiting
		env.waiting = nil
		for _, wait := range waiting {
			wait(object, err)
		}
	}
	library, _, err := webViewInstall()
	if err != nil {
		finish(0, err)
		return
	}
	dll, err := syscall.LoadDLL(library)
	if err != nil {
		finish(0, fmt.Errorf("windows: load the WebView2 runtime: %w", err))
		return
	}
	create, err := dll.FindProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		finish(0, fmt.Errorf("windows: the WebView2 runtime lacks its entry point: %w", err))
		return
	}
	if env.proxy != "" {
		userData = proxyFolder(userData, env.slot)
	}
	folder, err := syscall.UTF16PtrFromString(userData)
	if err != nil {
		finish(0, err)
		return
	}
	if env.proxy != "" {
		// The runtime reads its browser's extra arguments from the process environment when it
		// starts one; they are set for that moment only.
		previous, had := syscall.Getenv(browserArgumentsVariable)
		if err := setProcessVariable(browserArgumentsVariable, proxyBrowserArguments(previous, env.proxy), true); err != nil {
			finish(0, err)
			return
		}
		defer setProcessVariable(browserArgumentsVariable, previous, had)
	}
	handler := newHandler(func(status, object uintptr) uintptr {
		if int32(uint32(status)) < 0 || object == 0 {
			finish(0, fmt.Errorf("windows: create the WebView2 environment: HRESULT %#x", uint32(status)))
			return 0
		}
		comCall0(object, 1) // the runtime releases its reference when the call returns
		finish(object, nil)
		return 0
	})
	// (checkRunningInstance, runtimeType installed, user data folder, no options, completion)
	status, _, _ := create.Call(1, 0, uintptr(unsafe.Pointer(folder)), 0, handler)
	if int32(uint32(status)) < 0 {
		finish(0, fmt.Errorf("windows: start the WebView2 environment: HRESULT %#x", uint32(status)))
	}
}

const browserArgumentsVariable = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"

var setEnvironmentVariable = kernel.NewProc("SetEnvironmentVariableW")

// setProcessVariable sets the variable in the process environment, which the runtime reads, or
// removes it when set is false.
func setProcessVariable(name, value string, set bool) error {
	key, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var text *uint16
	if set {
		if text, err = syscall.UTF16PtrFromString(value); err != nil {
			return err
		}
	}
	if ok, _, err := setEnvironmentVariable.Call(uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(text))); ok == 0 {
		return fmt.Errorf("windows: set %s: %w", name, err)
	}
	return nil
}

// proxyBrowserArguments sends every request through the SOCKS5 proxy, loopback included, with
// names resolved by the proxy: the browser resolves nothing itself and WebRTC sends no UDP around
// it. The arguments already set come first, so these win.
func proxyBrowserArguments(existing, proxy string) string {
	arguments := "--proxy-server=socks5://" + proxy +
		" --proxy-bypass-list=<-loopback>" +
		` "--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE ` + proxyHost(proxy) + `"` +
		" --force-webrtc-ip-handling-policy=disable_non_proxied_udp"
	if proxy == platform.WebProxyDirect {
		arguments = "--no-proxy-server"
	}
	if existing = strings.TrimSpace(existing); existing != "" {
		return existing + " " + arguments
	}
	return arguments
}

const errorSharingViolation = syscall.Errno(32)

// proxyHost is the IP of a host:port the application has checked.
func proxyHost(address string) string {
	if colon := strings.LastIndexByte(address, ':'); colon >= 0 {
		address = address[:colon]
	}
	return strings.Trim(address, "[]")
}

// wideString copies a string the runtime allocated and frees it.
func wideString(address uintptr) string {
	if address == 0 {
		return ""
	}
	defer coTaskMemFree.Call(address)
	var units []uint16
	for offset := uintptr(0); ; offset += 2 {
		unit := *(*uint16)(pointer(address + offset))
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	return syscall.UTF16ToString(append(units, 0))
}

func wide(text string) *uint16 {
	pointer, err := syscall.UTF16PtrFromString(text)
	if err != nil { // the text holds a NUL
		pointer, _ = syscall.UTF16PtrFromString("")
	}
	return pointer
}

// The vtable slots used, counted from IUnknown's three.
const (
	envCreateController = 3
	envCreateResponse   = 4
	// ICoreWebView2Environment10 offers controller options and a controller made with them. It
	// comes from the WebView2 SDK 1.0.1210.39 and Runtime 101:
	// CreateCoreWebView2ControllerOptions and CreateCoreWebView2ControllerWithOptions.
	envCreateControllerOptions     = 20
	envCreateControllerWithOptions = 21
	// ICoreWebView2ControllerOptions, in IDL order: get_ProfileName 3, put_ProfileName 4,
	// get_IsInPrivateModeEnabled 5, put_IsInPrivateModeEnabled 6.
	optionsPutProfileName     = 4
	optionsPutInPrivateMode   = 6
	controllerPutVisible      = 4
	controllerPutBounds       = 6
	controllerMoveFocus       = 12
	controllerClose           = 24
	controllerGetWebView      = 25
	viewGetSettings           = 3
	settingsGetUserAgent      = 21
	settingsPutUserAgent      = 22
	viewNavigate              = 5
	viewNavigateToString      = 6
	viewAddNavStarting        = 7
	viewAddContentLoading     = 9
	viewAddNavCompleted       = 15
	viewAddFrameNavStarting   = 17
	viewAddNewWindowRequested = 44
	viewAddScriptOnCreate     = 27
	viewExecuteScript         = 29
	viewReload                = 31
	viewPostWebMessageAsJSON  = 32
	viewAddMessageReceived    = 34
	viewGoBack                = 40
	viewGoForward             = 41
	viewGetSource             = 4
	// The page's own state, in ICoreWebView2's IDL order: get_CanGoBack 38, get_CanGoForward 39,
	// get_DocumentTitle 48 (add_DocumentTitleChanged is 46, remove_DocumentTitleChanged 47). The
	// load's end is NavigationCompleted 15 on that same interface, and a failed one is told apart
	// through its event args below.
	viewGetCanGoBack     = 38
	viewGetCanGoForward  = 39
	viewGetDocumentTitle = 48
	// OpenDevToolsWindow follows RemoveHostObjectFromScript 50.
	viewOpenDevToolsWindow = 51
	viewAddWebResourceReq  = 55
	viewAddResourceFilter  = 57
	// ICoreWebView2_2 adds get_CookieManager after DOMContentLoaded (slot 66).
	view2GetCookieManager   = 66
	cookieManagerGetCookies = 5
	cookieListGetCount      = 3
	cookieListGetValueAtIdx = 4
	cookieGetName           = 3
	cookieGetValue          = 4
	cookieGetDomain         = 6
	cookieGetPath           = 7
	cookieGetExpires        = 8
	cookieGetIsHTTPOnly     = 10
	cookieGetSameSite       = 12
	cookieGetIsSecure       = 14
	cookieGetIsSession      = 16
	// ICoreWebView2_4 adds DownloadStarting after every ICoreWebView2_3 method.
	viewAddDownloadStarting = 75
	messageTryGetString     = 5
	// ICoreWebView2NavigationCompletedEventArgs: get_IsSuccess 3, get_WebErrorStatus 4.
	navigationCompletedIsSuccess = 3
	navigationCompletedError     = 4
	startingGetURI               = 3
	startingGetUserGesture       = 4
	startingGetRedirected        = 5
	startingPutCancel            = 8
	newWindowGetURI              = 3
	newWindowPutHandled          = 6
	downloadArgsGetOperation     = 3
	downloadArgsPutCancel        = 5
	downloadArgsGetResultPath    = 6
	downloadArgsPutResultPath    = 7
	downloadArgsPutHandled       = 9
	downloadAddStateChanged      = 7
	downloadRemoveStateChanged   = 8
	downloadGetURI               = 9
	downloadGetState             = 16
	downloadStateInterrupted     = 1
	downloadStateCompleted       = 2
	resourceArgsGetRequest       = 3
	resourceArgsPutResponse      = 5
	// ICoreWebView2WebResourceRequestedEventArgs::GetDeferral holds the request open.
	resourceArgsGetDeferral = 6
	// ICoreWebView2Deferral::Complete says the request may continue.
	deferralComplete      = 3
	resourceRequestGetURI = 3
	resourceContextAll    = 0
)

// ICoreWebView2's ProcessFailed event and what its arguments report: add_ProcessFailed is 25, before
// AddScriptToExecuteOnDocumentCreated 27, and get_ProcessFailedKind is 3, which says which process
// the runtime lost. ICoreWebView2ProcessFailedEventArgs2 (WebView2 SDK 1.0.818.41, Runtime 94) adds
// get_Reason 4, which says why: the kind alone cannot tell a crash from a process the system
// reclaimed under memory pressure.
const (
	viewAddProcessFailed = 25
	processFailedKind    = 3
	processFailedReason  = 4
)

// iidEnvironment10 is ICoreWebView2Environment10, which offers the controller options an InPrivate
// page is made with. It comes from the WebView2 SDK 1.0.1210.39 and Runtime 101 (Edge 101); a
// runtime older than that does not answer for it.
var iidEnvironment10 = guid{0xee0eb9df, 0x6f12, 0x46ce, [8]byte{0xb5, 0x3f, 0x3f, 0x47, 0xb9, 0xc9, 0x28, 0xe0}}

// ICoreWebView2Settings2 from WebView2 SDK WebView2.h; UserAgent follows base settings.
var iidSettings2 = guid{0xee9a0f68, 0xf46c, 0x4e32, [8]byte{0xac, 0x23, 0xef, 0x8c, 0xac, 0x22, 0x4d, 0x2a}}

// iidWebView2_2 is ICoreWebView2_2, which exposes get_CookieManager.
var iidWebView2_2 = guid{0x9e8f0cf8, 0xe670, 0x4b5e, [8]byte{0xb2, 0xbc, 0x73, 0xe0, 0x61, 0xe3, 0x18, 0x4c}}

// iidProcessFailedArgs2 is ICoreWebView2ProcessFailedEventArgs2, the arguments of ProcessFailed that
// say why the process went (WebView2 SDK 1.0.818.41, Runtime 94 and newer, which is older than the
// runtime 101 that an ephemeral page already needs); a runtime without it gives the kind alone.
var iidProcessFailedArgs2 = guid{0x4dab9422, 0x46fa, 0x4c3e, [8]byte{0xa5, 0xd2, 0x41, 0xd2, 0x07, 0x1d, 0x36, 0x80}}
