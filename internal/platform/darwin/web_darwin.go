package darwin

/*
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework QuartzCore -framework Network
#include <stdlib.h>
#include "web_darwin.h"
*/
import "C"

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

// partitionIdentifier gives WebKit the same persistent store for a partition name on every launch.
func partitionIdentifier(name string) string {
	sum := sha1.Sum([]byte("viva-storage-partition:" + name))
	sum[6] = sum[6]&0x0f | 0x50 // version 5
	sum[8] = sum[8]&0x3f | 0x80 // RFC 4122 variant
	text := hex.EncodeToString(sum[:16])
	return strings.ToUpper(text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32])
}

// Web pages inside the window (ADR 0064): WKWebView, one per page, subviews of the window's Metal
// view and above its layer. A page gives way where Viva draws over it (platform.NativeCuts): those
// parts are masked off, so Viva's picture shows, and refuse the pointer, so Viva gets it. The
// engine is the system's; nothing is loaded until the first page opens.

// webState is the pages of one window.
type webState struct {
	run   *runState
	token unsafe.Pointer
	// pages by view id; rects are the places the application declared, rectangles and labels what
	// Viva draws, as the last frames left them.
	pages      map[uint32]*darwinWeb
	rects      []platform.NativeView
	rectangles []render.Rectangle
	labels     []platform.TextLabel
	cuts       []gfx.Rect
	masks      []gfx.Clip
	scratch    []C.double
}

// darwinWeb is one page.
type darwinWeb struct {
	state  *webState
	id     uint32
	native unsafe.Pointer
	config platform.WebViewConfig
	closed bool
	// refused is a navigation the application's Navigate cancelled. The engine may report the
	// cancellation as the navigation's end, which the application already answered.
	refused bool
	// failure is why the page's content process is gone, WebProcessNoFailure while it is there:
	// the delegate reports the termination without a reason, and a navigation that starts again
	// clears it.
	failure platform.WebProcessFailure
	// placed is where the page was last put, to leave AppKit alone when nothing changed.
	placed  platform.NativeView
	cutsSet []gfx.Clip
	visible int
	shown   bool
}

func newWebState(run *runState, host *platform.WebHost, initial []platform.NativeView) *webState {
	w := &webState{run: run, pages: map[uint32]*darwinWeb{}}
	for _, view := range initial {
		view.Covers = slices.Clone(view.Covers)
		w.rects = append(w.rects, view)
	}
	host.Open = w.open
	return w
}

// open is WebHost.Open.
func (w *webState) open(config platform.WebViewConfig) (platform.WebView, error) {
	if config.Partition != "" && config.Ephemeral {
		// A non-persistent store cannot be named: WKWebsiteDataStore has one, shared by every page
		// that asks for it, so a page of a named partition that must keep nothing is refused rather
		// than opened in the named store, which persists.
		return nil, fmt.Errorf("%w: macOS cannot name a store that keeps nothing: a named storage partition persists on WKWebView", platform.ErrWebViewUnsupported)
	}
	if config.Partition != "" && config.Proxy != "" {
		// The proxy is a setting of the store, and one store cannot carry two: two pages of one
		// partition could not disagree about it.
		return nil, fmt.Errorf("%w: macOS cannot combine a named storage partition with a proxy: the proxy belongs to the store the partition names", platform.ErrWebViewUnsupported)
	}
	direct := C.int(0)
	if config.Proxy != "" {
		if config.Proxy != platform.WebProxyDirect {
			return nil, fmt.Errorf("%w: macOS cannot hold a page to a SOCKS5 proxy", platform.ErrWebViewUnsupported)
		}
		if C.viva_web_direct_supported() == 0 {
			return nil, fmt.Errorf("%w: direct web networking requires macOS 14 or newer", platform.ErrWebViewUnsupported)
		}
		direct = 1
	}
	if w.run.closed || w.token == nil {
		// The first frame is painted while the window is being made.
		return nil, fmt.Errorf("%w: it has closed, or WebHost.OnReady has not run yet", platform.ErrWebViewUnsupported)
	}
	if w.pages[config.ID] != nil {
		return nil, fmt.Errorf("darwin: a web view with id %d is already open", config.ID)
	}
	view := C.viva_application_window_view(w.token)
	if view == nil {
		return nil, platform.ErrWebViewUnsupported
	}
	var url, html, base, scheme, userAgentSuffix *C.char
	for _, field := range []struct {
		text string
		out  **C.char
	}{{config.URL, &url}, {config.HTML, &html}, {config.BaseURL, &base}, {config.UserAgentSuffix, &userAgentSuffix}} {
		*field.out = C.CString(field.text)
		defer C.free(unsafe.Pointer(*field.out))
	}
	if config.Scheme != nil {
		scheme = C.CString(config.Scheme.Name)
		defer C.free(unsafe.Pointer(scheme))
	}
	scriptText := platform.WebBridgeScript
	mainFrameOnly := C.int(0)
	if config.BridgeMainFrameOnly {
		scriptText = platform.WebBridgeMainFrameOnlyScript
		mainFrameOnly = 1
	}
	script := C.CString(scriptText)
	defer C.free(unsafe.Pointer(script))
	var ephemeral C.int
	if config.Ephemeral {
		ephemeral = 1
	}
	var partition *C.char
	if config.Partition != "" {
		if C.viva_web_partition_supported() == 0 {
			return nil, fmt.Errorf("darwin: a named storage partition needs macOS 14 or newer: %w", platform.ErrWebViewUnsupported)
		}
		partition = C.CString(partitionIdentifier(config.Partition))
		defer C.free(unsafe.Pointer(partition))
	}
	var failure *C.char
	native := C.viva_web_open(view, C.uint32_t(config.ID), C.uintptr_t(w.run.callbackHandle), url, html, base, script, mainFrameOnly, scheme, ephemeral, direct, userAgentSuffix, partition, &failure)
	if native == nil {
		message := "the page could not be created"
		if failure != nil {
			message = C.GoString(failure)
			C.free(unsafe.Pointer(failure))
		}
		return nil, fmt.Errorf("darwin: %s", message)
	}
	C.viva_web_set_top_corner_radius(native, C.double(config.TopCornerRadius))
	page := &darwinWeb{state: w, id: config.ID, native: native, config: config}
	w.pages[config.ID] = page
	w.layout(true)
	return page, nil
}

func (page *darwinWeb) usable() bool { return !page.closed && !page.state.run.closed }

func (page *darwinWeb) Load(address string) {
	if page.usable() {
		text := C.CString(address)
		defer C.free(unsafe.Pointer(text))
		C.viva_web_load(page.native, text)
	}
}

func (page *darwinWeb) LoadHTML(html, base string) {
	if page.usable() {
		h, b := C.CString(html), C.CString(base)
		defer C.free(unsafe.Pointer(h))
		defer C.free(unsafe.Pointer(b))
		C.viva_web_load_html(page.native, h, b)
	}
}

func (page *darwinWeb) Reload() {
	if page.usable() {
		C.viva_web_reload(page.native)
	}
}

func (page *darwinWeb) Back() {
	if page.usable() {
		C.viva_web_back(page.native)
	}
}

func (page *darwinWeb) Forward() {
	if page.usable() {
		C.viva_web_forward(page.native)
	}
}

// Title is the title of the page's current document, which the engine keeps for the view: empty
// before it has one, and once the page has closed.
func (page *darwinWeb) Title() string {
	if !page.usable() {
		return ""
	}
	text := C.viva_web_title(page.native)
	if text == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(text))
	return C.GoString(text)
}

// CanGoBack and CanGoForward ask the engine about the page's history.
func (page *darwinWeb) CanGoBack() bool {
	return page.usable() && C.viva_web_can_go_back(page.native) != 0
}

func (page *darwinWeb) CanGoForward() bool {
	return page.usable() && C.viva_web_can_go_forward(page.native) != 0
}

// IsLoading is the engine's own answer for the load it is in the middle of.
func (page *darwinWeb) IsLoading() bool {
	return page.usable() && C.viva_web_is_loading(page.native) != 0
}

// ProcessFailure is why the page's process is gone, WebProcessNoFailure while it is there.
func (page *darwinWeb) ProcessFailure() platform.WebProcessFailure { return page.failure }

func (page *darwinWeb) Eval(script string) {
	if page.usable() {
		text := C.CString(script)
		defer C.free(unsafe.Pointer(text))
		C.viva_web_eval(page.native, text)
	}
}

func (page *darwinWeb) PostMessage(text string) {
	encoded, err := json.Marshal(text)
	if err != nil {
		return
	}
	page.Eval("window.viva.deliver(" + string(encoded) + ");")
}

func (page *darwinWeb) Focus() {
	if page.usable() {
		C.viva_web_focus(page.native)
	}
}

// ShowDevTools opens Web Inspector for the page. A WebKit without the inspector SPI still leaves the
// page inspectable, and says it could not open the inspector itself.
func (page *darwinWeb) ShowDevTools() error {
	if !page.usable() {
		return fmt.Errorf("darwin: the web view with id %d is closed", page.id)
	}
	if C.viva_web_show_dev_tools(page.native) == 0 {
		return fmt.Errorf("%w: this WebKit cannot open Web Inspector from the application; the page is inspectable from its context menu or Safari's Develop menu", platform.ErrWebViewUnsupported)
	}
	return nil
}

var _ platform.WebDevTools = (*darwinWeb)(nil)
var _ platform.WebCookies = (*darwinWeb)(nil)

type darwinCookieRequest struct {
	page *darwinWeb
	url  string
	done func([]platform.WebCookie, error)
}

type darwinDownloadTarget struct {
	tempPath  string
	finalPath string
}

var (
	darwinCookieMu      sync.Mutex
	darwinCookieNext    uint64
	darwinCookiePending = map[uint64]darwinCookieRequest{}

	darwinDownloadMu      sync.Mutex
	darwinDownloadTargets = map[uint64]darwinDownloadTarget{}
)

// Cookies asynchronously reads HTTP cookies from this page's WKWebsiteDataStore.
func (page *darwinWeb) Cookies(address string, done func([]platform.WebCookie, error)) error {
	if done == nil {
		return errors.New("darwin: web cookies completion callback is required")
	}
	if !page.usable() {
		return platform.ErrWebViewClosed
	}
	if _, _, _, err := platform.ParseCookieFilterURL(address); err != nil {
		return err
	}
	darwinCookieMu.Lock()
	darwinCookieNext++
	request := darwinCookieNext
	darwinCookiePending[request] = darwinCookieRequest{page: page, url: address, done: done}
	darwinCookieMu.Unlock()

	C.viva_web_cookies(page.native, C.uint64_t(request))
	return nil
}

func (page *darwinWeb) Close() {
	if !page.usable() {
		return
	}
	page.closed = true
	delete(page.state.pages, page.id)
	var cancelled []func([]platform.WebCookie, error)
	darwinCookieMu.Lock()
	for id, req := range darwinCookiePending {
		if req.page == page {
			delete(darwinCookiePending, id)
			cancelled = append(cancelled, req.done)
		}
	}
	darwinCookieMu.Unlock()
	for _, done := range cancelled {
		if done != nil {
			done(nil, platform.ErrWebViewClosed)
		}
	}
	C.viva_web_close(page.native)
}

// frame takes what a frame says about the pages and what Viva draws, and lays them out again when
// any of it changed.
func (w *webState) frame(frame platform.Frame) {
	changed := false
	if frame.NativeViews != nil {
		w.rects = w.rects[:0]
		for _, view := range frame.NativeViews {
			view.Covers = slices.Clone(view.Covers)
			w.rects = append(w.rects, view)
		}
		changed = true
	}
	if !frame.Update.Empty() {
		w.rectangles = frame.Rectangles
		changed = true
	}
	if frame.TextLabels != nil {
		w.labels = frame.TextLabels
		changed = true
	}
	if changed {
		w.layout(false)
	}
}

// layout puts every page where the application declared it, cut where Viva draws over it.
func (w *webState) layout(force bool) {
	for id, page := range w.pages {
		view, found := platform.NativeView{}, false
		for _, candidate := range w.rects {
			if candidate.ID == id {
				view, found = candidate, true
				break
			}
		}
		if !found {
			if page.shown || force {
				page.shown = false
				C.viva_web_place(page.native, 0, 0, 0, 0, 0, nil, 0, 0)
			}
			continue
		}
		w.cuts = platform.NativeCutsWithMasks(view, w.rectangles, w.labels, w.cuts[:0], &w.masks)
		visible := len(w.masks)
		w.cuts = platform.NativeCovers(view, w.cuts[:0])
		for _, cover := range w.cuts {
			w.masks = append(w.masks, gfx.Clip{Bounds: cover})
		}
		if !force && page.shown && page.placed.Bounds == view.Bounds && page.visible == visible && slices.Equal(page.cutsSet, w.masks) {
			continue
		}
		page.placed, page.visible, page.shown = view, visible, true
		page.cutsSet = append(page.cutsSet[:0], w.masks...)
		w.scratch = w.scratch[:0]
		for _, mask := range w.masks {
			cut := mask.Bounds
			w.scratch = append(w.scratch, C.double(cut.X), C.double(cut.Y), C.double(cut.Width), C.double(cut.Height), C.double(mask.Radius))
		}
		var cuts *C.double
		if len(w.scratch) > 0 {
			cuts = &w.scratch[0]
		}
		b := view.Bounds
		C.viva_web_place(page.native, 1, C.double(b.X), C.double(b.Y), C.double(b.Width), C.double(b.Height), cuts, C.size_t(visible), C.size_t(len(w.masks)))
	}
}

// closeAll forgets the pages of a window that is going away; its views take them with them.
func (w *webState) closeAll() {
	for _, page := range w.pages {
		page.closed = true
		// An answer still being made would otherwise message a task of a view that no longer exists.
		C.viva_web_cancel_scheme_tasks(page.native)
	}
	clear(w.pages)
}

func pageOf(handle C.uintptr_t, id C.uint32_t) *darwinWeb {
	state, ok := runStateFor(handle)
	if !ok || state.web == nil {
		return nil
	}
	return state.web.pages[uint32(id)]
}

//export vivaWebMessage
func vivaWebMessage(handle C.uintptr_t, id C.uint32_t, utf8 *C.char) {
	if page := pageOf(handle, id); page != nil && page.config.OnMessage != nil {
		page.config.OnMessage(C.GoString(utf8))
	}
}

// vivaWebLoad reports one step of a navigation: its address, and for a navigation the engine could
// not load, the domain, code and words of its error. domain is NULL for a navigation that loaded.
//
//export vivaWebLoad
func vivaWebLoad(handle C.uintptr_t, id C.uint32_t, phase C.int, url, domain *C.char, code C.int, description *C.char) {
	page := pageOf(handle, id)
	if page == nil {
		return
	}
	loadPhase := platform.WebLoadPhase(phase)
	// A navigation the application refused is not reported: what the engine says about it is the
	// answer the application gave.
	if loadPhase == platform.WebLoadFinished && page.refused {
		page.refused = false
		return
	}
	if loadPhase == platform.WebLoadStarted {
		page.refused = false
		// A page that loads again has a content process again, so the one it lost is no longer
		// what it is.
		page.failure = platform.WebProcessNoFailure
	}
	if page.config.OnLoad == nil {
		return
	}
	failure := platform.WebLoadNoError
	if domain != nil {
		failure = platform.WebLoadErrorFromDarwinError(C.GoString(domain), int(code))
	}
	page.config.OnLoad(platform.WebLoad{
		Phase: loadPhase, URL: C.GoString(url), Title: page.Title(),
		Code: failure, Description: C.GoString(description),
	})
}

// vivaWebProcessTerminated reports a page whose content process is gone: the delegate's
// webViewWebContentProcessDidTerminate: names no reason at all, so the page is WebProcessUnknown in
// the terms of internal/platform, and it draws nothing until it is loaded again.
//
//export vivaWebProcessTerminated
func vivaWebProcessTerminated(handle C.uintptr_t, id C.uint32_t) {
	page := pageOf(handle, id)
	if page == nil || !page.usable() {
		return
	}
	page.failure = platform.WebProcessFailureDarwinTermination
	if page.config.OnProcessFailed != nil {
		page.config.OnProcessFailed(page.failure)
	}
}

// vivaWebNavigate asks the application about a navigation before WebKit makes it. It answers 1 to
// allow, which is what an application that set no Navigate wants.
//
//export vivaWebNavigate
func vivaWebNavigate(handle C.uintptr_t, id C.uint32_t, url *C.char, mainFrame, userGesture C.int) C.int {
	page := pageOf(handle, id)
	if page == nil || page.config.Navigate == nil {
		return 1
	}
	navigation := platform.WebNavigation{
		URL:         C.GoString(url),
		MainFrame:   mainFrame != 0,
		UserGesture: userGesture != 0,
	}
	if page.config.Navigate(navigation) {
		if mainFrame != 0 {
			page.refused = false
		}
		return 1
	}
	// A refused navigation that was already loading is interrupted by the engine, which reports
	// the interruption as a failed load: the application answered it, so it is not reported.
	// Only a main-frame refusal can end the reported load; a refused subframe leaves the main
	// frame's load to finish and be reported as usual.
	if mainFrame != 0 {
		page.refused = true
	}
	return 0
}

// vivaWebNewWindow asks the application about a window.open or target=_blank. It answers 1 when the
// address was handed to the system's browser, and 0 otherwise; the page itself is never opened in
// the window.
//
//export vivaWebNewWindow
func vivaWebNewWindow(handle C.uintptr_t, id C.uint32_t, url *C.char) C.int {
	page := pageOf(handle, id)
	if page == nil || page.config.NewWindow == nil {
		return 0
	}
	address := C.GoString(url)
	if !page.config.NewWindow(address) || !platform.OpenableURL(address) {
		return 0
	}
	_ = OpenURL(address)
	return 1
}

// vivaWebDownload asks the application about a download before its body is written. It answers 1
// to allow and 0 otherwise, which is what an application that set neither Download nor
// DownloadDestination wants.
//
//export vivaWebDownload
func vivaWebDownload(handle C.uintptr_t, id C.uint32_t, url *C.char) C.int {
	page := pageOf(handle, id)
	if page == nil || !platform.AllowDownload(page.config, C.GoString(url)) {
		return 0
	}
	return 1
}

func darwinDecodeCharset(raw []byte, charset string) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	cs := C.CString(charset)
	defer C.free(unsafe.Pointer(cs))
	decoded := C.viva_web_decode_charset((*C.uchar)(unsafe.Pointer(&raw[0])), C.size_t(len(raw)), cs)
	if decoded == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(decoded))
	return C.GoString(decoded), true
}

// vivaWebDownloadPath is where a download the application allowed is saved: either a temporary
// sibling path for DownloadDestination (committed atomically in vivaWebDownloadDone on success), or
// a free name under folder (or the user's downloads folder). Returning NULL cancels the download.
// The caller frees the result.
//
//export vivaWebDownloadPath
func vivaWebDownloadPath(handle C.uintptr_t, id C.uint32_t, downloadID C.uint64_t, folder, disposition, suggested, address *C.char) *C.char {
	resolved := darwinResolveDownloadPath(
		pageOf(handle, id),
		uint64(downloadID),
		C.GoString(folder),
		C.GoString(disposition),
		C.GoString(suggested),
		C.GoString(address),
	)
	if resolved == "" {
		return nil
	}
	return C.CString(resolved)
}

func darwinResolveDownloadPath(page *darwinWeb, downloadID uint64, folder, disposition, suggested, urlText string) string {
	name := platform.DecodeDownloadFileName(disposition, suggested, urlText, darwinDecodeCharset)
	if page != nil && page.config.DownloadDestination != nil {
		finalPath, tempPath, ok := platform.PrepareDownloadDestination(page.config.DownloadDestination(urlText, name))
		if !ok {
			return ""
		}
		darwinDownloadMu.Lock()
		darwinDownloadTargets[downloadID] = darwinDownloadTarget{tempPath: tempPath, finalPath: finalPath}
		darwinDownloadMu.Unlock()
		return tempPath
	}
	directory := folder
	if directory == "" {
		directory = platform.DownloadsFolder()
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return ""
	}
	return platform.FreeDownloadPath(directory, name)
}

// vivaWebDownloadDone commits a staged DownloadDestination temporary file on success or removes it
// on failure/cancellation without touching any existing file at the final destination.
//
//export vivaWebDownloadDone
func vivaWebDownloadDone(downloadID C.uint64_t, succeeded C.int) {
	darwinFinishDownload(uint64(downloadID), succeeded != 0)
}

func darwinFinishDownload(downloadID uint64, succeeded bool) {
	darwinDownloadMu.Lock()
	target, ok := darwinDownloadTargets[downloadID]
	delete(darwinDownloadTargets, downloadID)
	darwinDownloadMu.Unlock()
	if !ok {
		return
	}
	if succeeded {
		_ = platform.CommitDownloadDestination(target.tempPath, target.finalPath)
		return
	}
	platform.CleanupDownloadTemp(target.tempPath)
}

func darwinDecodeCookiesJSON(data []byte) ([]platform.WebCookie, error) {
	var raw []struct {
		Name        string  `json:"name"`
		Value       string  `json:"value"`
		Domain      string  `json:"domain"`
		Path        string  `json:"path"`
		HostOnly    bool    `json:"hostOnly"`
		Secure      bool    `json:"secure"`
		HTTPOnly    bool    `json:"httpOnly"`
		SessionOnly bool    `json:"sessionOnly"`
		ExpiresUnix float64 `json:"expiresUnix"`
		SameSite    uint8   `json:"sameSite"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	cookies := make([]platform.WebCookie, len(raw))
	for index, item := range raw {
		var expires time.Time
		if !item.SessionOnly && !math.IsNaN(item.ExpiresUnix) && !math.IsInf(item.ExpiresUnix, 0) {
			sec, frac := math.Modf(item.ExpiresUnix)
			expires = time.Unix(int64(sec), int64(frac*1e9)).UTC()
		}
		sameSite := platform.WebCookieSameSiteNone
		switch item.SameSite {
		case 1:
			sameSite = platform.WebCookieSameSiteLax
		case 2:
			sameSite = platform.WebCookieSameSiteStrict
		}
		cookies[index] = platform.WebCookie{
			Name:     item.Name,
			Value:    item.Value,
			Domain:   item.Domain,
			Path:     item.Path,
			Expires:  expires,
			HostOnly: item.HostOnly,
			Secure:   item.Secure,
			HTTPOnly: item.HTTPOnly,
			SameSite: sameSite,
		}
	}
	return cookies, nil
}

// vivaWebCookies completes a Cookies request on the main thread.
//
//export vivaWebCookies
func vivaWebCookies(request C.uint64_t, payload *C.char) {
	var data []byte
	if payload != nil {
		data = []byte(C.GoString(payload))
	}
	darwinCompleteCookies(uint64(request), data, payload != nil, time.Now())
}

func darwinCompleteCookies(request uint64, data []byte, hasPayload bool, now time.Time) {
	darwinCookieMu.Lock()
	pending, ok := darwinCookiePending[request]
	delete(darwinCookiePending, request)
	darwinCookieMu.Unlock()
	if !ok || pending.done == nil {
		return
	}
	if pending.page != nil && pending.page.closed {
		pending.done(nil, platform.ErrWebViewClosed)
		return
	}
	if !hasPayload {
		pending.done(nil, errors.New("darwin: failed to read web cookies"))
		return
	}
	cookies, err := darwinDecodeCookiesJSON(data)
	if err != nil {
		pending.done(nil, err)
		return
	}
	filtered, err := platform.FilterWebCookies(cookies, pending.url, now)
	if err != nil {
		pending.done(nil, err)
		return
	}
	pending.done(filtered, nil)
}

//export vivaWebServe
func vivaWebServe(handle C.uintptr_t, id C.uint32_t, scheme, path *C.char, status *C.int, headers **C.char, data **C.uchar, length *C.size_t) C.int {
	page := pageOf(handle, id)
	if page == nil || page.config.Scheme == nil ||
		!strings.EqualFold(page.config.Scheme.Name, C.GoString(scheme)) {
		return 0
	}
	response, found := platform.ServeWebScheme(page.config.Scheme, C.GoString(path))
	answer := platform.AnswerWebResponse(response, found)
	*status = C.int(answer.Status)
	*headers = C.CString(answer.HeaderBlock())
	*data = (*C.uchar)(C.CBytes(answer.Body))
	*length = C.size_t(len(answer.Body))
	return 1
}

//export vivaWebServeAsync
func vivaWebServeAsync(handle C.uintptr_t, id C.uint32_t, scheme, path *C.char, request C.uint64_t) C.int {
	page := pageOf(handle, id)
	if page == nil || page.config.Scheme == nil || page.config.Scheme.ServeAsync == nil ||
		!strings.EqualFold(page.config.Scheme.Name, C.GoString(scheme)) {
		return 0
	}
	serve := page.config.Scheme.ServeAsync
	var answered sync.Once
	serve(platform.WebRequest{Path: C.GoString(path)}, func(response platform.WebResponse) {
		// A request has one answer: a second call has nothing left to answer into, and the bridge
		// frees the buffers of one whose page closed meanwhile.
		answered.Do(func() {
			answer := platform.AnswerWebResponse(response, true)
			C.viva_web_scheme_answer(request, C.int(answer.Status), C.CString(answer.HeaderBlock()),
				(*C.uchar)(C.CBytes(answer.Body)), C.size_t(len(answer.Body)))
		})
	})
	return 1
}

//export vivaWebReady
func vivaWebReady(handle C.uintptr_t) {
	state, ok := runStateFor(handle)
	if !ok || state.web == nil || state.webReady == nil {
		return
	}
	state.webReady()
}
