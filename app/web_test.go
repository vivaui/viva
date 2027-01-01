package app

import (
	"errors"
	"math"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

func TestNativeViewsReachThePlatformWhenTheyChange(t *testing.T) {
	var canvas gfx.Canvas
	var declare bool
	config := Config{Title: "web", Width: 200, Height: 100, Paint: func(canvas *gfx.Canvas, size gfx.Size) {
		if declare {
			canvas.PushLayer(1)
			canvas.Clip(gfx.Rect{X: 0, Y: 0, Width: 150, Height: 100})
			canvas.NativeView(4, gfx.Rect{X: 10, Y: 20, Width: 300, Height: 60})
		}
	}}
	painter := newTestPainter(t, &canvas, config)
	frame, err := painter.repaint(frametrace.Invalidate)
	if err != nil || frame.NativeViews != nil {
		t.Fatalf("with no view: %+v, %v", frame.NativeViews, err)
	}
	declare = true
	if frame, err = painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if len(frame.NativeViews) != 1 || frame.NativeViews[0].ID != 4 || frame.NativeViews[0].Bounds.Width != 140 {
		t.Fatalf("declared view = %+v, want id 4 cut to the clip", frame.NativeViews)
	}
	if frame, err = painter.repaint(frametrace.Invalidate); err != nil || frame.NativeViews != nil {
		t.Fatalf("an unchanged view was sent again: %+v, %v", frame.NativeViews, err)
	}
	declare = false
	if frame, err = painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if frame.NativeViews == nil || len(frame.NativeViews) != 0 {
		t.Fatalf("a view taken away must be told as an empty, non-nil list: %#v", frame.NativeViews)
	}
}

func TestOpeningAPageWithoutAHostIsUnsupported(t *testing.T) {
	var host *WebHost
	if _, err := host.Open(WebViewConfig{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if _, err := (&WebHost{}).Open(WebViewConfig{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a host no window filled: %v", err)
	}
}

func TestDirectPageNetworkingReachesPlatform(t *testing.T) {
	var proxy string
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		proxy = config.Proxy
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{Proxy: WebProxyDirect}); !errors.Is(err, ErrUnsupported) || proxy != platform.WebProxyDirect {
		t.Fatalf("direct networking was not passed to the platform: proxy=%q err=%v", proxy, err)
	}
}

func TestAPageProxyMustBeOnThisMachine(t *testing.T) {
	var opened []string
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = append(opened, config.Proxy)
		return nil, platform.ErrWebViewUnsupported
	}}}
	for _, proxy := range []string{"10.0.0.2:1080", "localhost:1080", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:1080 --flag"} {
		if _, err := host.Open(WebViewConfig{Proxy: proxy}); err == nil || errors.Is(err, ErrUnsupported) {
			t.Errorf("proxy %q: err = %v, want it refused before the platform", proxy, err)
		}
	}
	if len(opened) != 0 {
		t.Fatalf("refused proxies reached the platform: %q", opened)
	}
	for _, proxy := range []string{"127.0.0.1:1080", "[::1]:1080"} {
		if _, err := host.Open(WebViewConfig{Proxy: proxy}); !errors.Is(err, ErrUnsupported) {
			t.Errorf("proxy %q: err = %v, want the platform's answer", proxy, err)
		}
	}
	if len(opened) != 2 || opened[0] != "127.0.0.1:1080" || opened[1] != "[::1]:1080" {
		t.Fatalf("the platform got %q", opened)
	}
}

func TestAWebSchemeIsCopiedForThePlatform(t *testing.T) {
	var opened platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	var asyncPath string
	scheme := &WebScheme{
		Name: "viva-app",
		Serve: func(path string) (string, []byte, bool) {
			return "text/html; charset=utf-8", []byte(path), true
		},
		Respond: func(request WebRequest) (WebResponse, bool) {
			return WebResponse{
				Status: 201, MIME: "text/css", Headers: map[string]string{"Cache-Control": "no-store"}, Data: []byte(request.Path),
			}, true
		},
		ServeAsync: func(request WebRequest, respond func(WebResponse)) {
			asyncPath = request.Path
			respond(WebResponse{Status: 202, Data: []byte(request.Path)})
		},
	}
	if _, err := host.Open(WebViewConfig{URL: "viva-app://host/index.html", Scheme: scheme}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if opened.Scheme == nil {
		t.Fatal("the platform got no scheme")
	}
	// The page holds its own copy: what the caller does to its value afterwards does not reach it.
	scheme.Name = "changed"
	scheme.Serve, scheme.Respond, scheme.ServeAsync = nil, nil, nil
	native := opened.Scheme
	if native.Name != "viva-app" || native.Serve == nil || native.Respond == nil || native.ServeAsync == nil {
		t.Fatalf("the platform got a changed scheme: %+v", native)
	}
	if mime, data, ok := native.Serve("index.html"); !ok || mime != "text/html; charset=utf-8" || string(data) != "index.html" {
		t.Fatalf("Serve = %q, %q, %v", mime, data, ok)
	}
	response, ok := native.Respond(platform.WebRequest{Path: "theme.css"})
	if !ok || response.Status != 201 || response.MIME != "text/css" || string(response.Data) != "theme.css" || response.Headers["Cache-Control"] != "no-store" {
		t.Fatalf("Respond = %+v, %v", response, ok)
	}
	var answered platform.WebResponse
	native.ServeAsync(platform.WebRequest{Path: "late"}, func(response platform.WebResponse) { answered = response })
	if asyncPath != "late" || answered.Status != 202 || string(answered.Data) != "late" {
		t.Fatalf("ServeAsync got %q and answered %+v", asyncPath, answered)
	}
}

func TestAPageWithoutASchemeGivesThePlatformNone(t *testing.T) {
	var opened platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{URL: "https://example.com/"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if opened.Scheme != nil {
		t.Fatalf("a page with no scheme got %+v", opened.Scheme)
	}
}

func TestNavigationDecisionsReachThePlatform(t *testing.T) {
	var got platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		got = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	navigate := func(navigation WebNavigation) bool {
		return navigation.URL == "viva-app://page/" && navigation.MainFrame
	}
	newWindow := func(url string) bool { return url == "https://example.com/" }
	download := func(url string) bool { return url == "viva-app://page/file.txt" }
	_, err := host.Open(WebViewConfig{
		URL: "viva-app://page/", Navigate: navigate, NewWindow: newWindow, Download: download,
		BridgeMainFrameOnly: true,
	})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if got.Navigate == nil || !got.Navigate(platform.WebNavigation{URL: "viva-app://page/", MainFrame: true}) {
		t.Fatal("Navigate is not the application's")
	}
	if got.Navigate(platform.WebNavigation{URL: "https://example.com/", MainFrame: true}) {
		t.Fatal("Navigate let an address through the application refused")
	}
	if got.NewWindow == nil || !got.NewWindow("https://example.com/") || got.NewWindow("viva-app://page/") {
		t.Fatal("NewWindow is not the application's")
	}
	if got.Download == nil || !got.Download("viva-app://page/file.txt") || got.Download("https://example.com/file.txt") {
		t.Fatal("Download is not the application's")
	}
	if !got.BridgeMainFrameOnly {
		t.Fatal("BridgeMainFrameOnly was not copied")
	}
}

func TestDownloadDestinationAndCookiesReachThePlatform(t *testing.T) {
	var got platform.WebViewConfig
	cookies := []platform.WebCookie{{
		Name:     "session_id",
		Value:    "sid-123",
		Domain:   ".example.com",
		Path:     "/",
		Secure:   true,
		HTTPOnly: true,
		SameSite: WebCookieSameSiteLax,
	}}
	var page *testCookieWebView
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		got = config
		page = &testCookieWebView{cookies: cookies}
		return page, nil
	}}}
	view, err := host.Open(WebViewConfig{
		URL: "https://example.com/",
		DownloadDestination: func(url, suggested string) string {
			return "/tmp/" + suggested
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.DownloadDestination == nil || got.DownloadDestination("https://example.com/a", "report.pdf") != "/tmp/report.pdf" {
		t.Fatal("DownloadDestination did not reach the platform")
	}
	var received []WebCookie
	var receivedErr error
	if err := view.Cookies("https://example.com/", func(items []WebCookie, err error) {
		received = items
		receivedErr = err
	}); err != nil {
		t.Fatalf("Cookies returned error: %v", err)
	}
	if receivedErr != nil || page.lastCookieURL != "https://example.com/" || len(received) != 1 ||
		received[0].Name != "session_id" || received[0].Value != "sid-123" ||
		!received[0].HTTPOnly || !received[0].Secure || received[0].SameSite != WebCookieSameSiteLax {
		t.Fatalf("Cookies got %+v, %v for %q", received, receivedErr, page.lastCookieURL)
	}

	// Empty cookie store returns an empty slice and nil error, distinct from ErrUnsupported.
	page.cookies = []platform.WebCookie{}
	received = nil
	if err := view.Cookies("", func(items []WebCookie, err error) {
		received = items
		receivedErr = err
	}); err != nil {
		t.Fatalf("empty store Cookies returned error: %v", err)
	}
	if receivedErr != nil || received == nil || len(received) != 0 {
		t.Fatalf("empty store got %#v, %v; want empty non-nil slice and nil error", received, receivedErr)
	}

	// Unsupported platforms (Linux, headless, web) return ErrUnsupported without invoking done.
	unsupported := &WebView{native: &testWebView{}}
	called := false
	err = unsupported.Cookies("https://example.com/", func([]WebCookie, error) {
		called = true
	})
	if !errors.Is(err, ErrUnsupported) || called {
		t.Fatalf("unsupported Cookies = %v (called=%v), want ErrUnsupported and no callback", err, called)
	}

	// Platform-reported ErrWebViewUnsupported wraps ErrUnsupported.
	page.err = platform.ErrWebViewUnsupported
	err = view.Cookies("https://example.com/", func([]WebCookie, error) {
		called = true
	})
	if !errors.Is(err, ErrUnsupported) || called {
		t.Fatalf("platform unsupported Cookies = %v (called=%v), want ErrUnsupported and no callback", err, called)
	}
	page.err = nil

	// Invalid filter URL, nil callback, nil view, and closed view return an error without calling done.
	if err := view.Cookies("not-a-url", func([]WebCookie, error) { called = true }); err == nil || called {
		t.Fatalf("invalid URL Cookies = %v (called=%v), want error and no callback", err, called)
	}
	if err := view.Cookies("", nil); err == nil {
		t.Fatal("nil callback Cookies = nil, want error")
	}
	if err := (*WebView)(nil).Cookies("", func([]WebCookie, error) { called = true }); err == nil || called {
		t.Fatalf("nil view Cookies = %v (called=%v), want error and no callback", err, called)
	}
	view.Close()
	if err := view.Cookies("", func([]WebCookie, error) { called = true }); err == nil || called {
		t.Fatalf("closed view Cookies = %v (called=%v), want error and no callback", err, called)
	}
}

type testCookieWebView struct {
	testWebView
	cookies       []platform.WebCookie
	lastCookieURL string
	err           error
}

func (view *testCookieWebView) Cookies(url string, done func([]platform.WebCookie, error)) error {
	if view.err != nil {
		return view.err
	}
	view.lastCookieURL = url
	done(view.cookies, nil)
	return nil
}

func TestNavigationDecisionsStayUnset(t *testing.T) {
	var got platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		got = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if got.Navigate != nil || got.NewWindow != nil || got.Download != nil || got.DownloadDestination != nil || got.BridgeMainFrameOnly {
		t.Fatalf("unset decisions reached the platform as %+v", got)
	}
}

func TestNativePresentationOptionsReachThePlatform(t *testing.T) {
	var got platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		got = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{TopCornerRadius: 24}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if got.TopCornerRadius != 24 {
		t.Fatalf("TopCornerRadius = %v", got.TopCornerRadius)
	}
	for _, invalid := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		if _, err := host.Open(WebViewConfig{TopCornerRadius: invalid}); err == nil || errors.Is(err, ErrUnsupported) {
			t.Fatalf("invalid radius %v was not rejected before the platform", invalid)
		}
	}
}

func TestEphemeralReachesThePlatformAndIsOffByDefault(t *testing.T) {
	var opened []platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = append(opened, config)
		return nil, platform.ErrWebViewUnsupported
	}}}
	for _, config := range []WebViewConfig{{}, {Ephemeral: true}} {
		if _, err := host.Open(config); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("open(%+v): err = %v", config, err)
		}
	}
	if len(opened) != 2 || opened[0].Ephemeral || !opened[1].Ephemeral {
		t.Fatalf("the platform got %+v, want the flag as the application set it", opened)
	}
}

// testWebView is a page as the platform hands one over: the state the test sets is what the
// application reads back, and nothing reaches a window.
type testWebView struct {
	title        string
	canGoBack    bool
	canGoForward bool
	loading      bool
	failure      platform.WebProcessFailure
	loaded       []string
}

func (view *testWebView) Load(url string) {
	view.loaded = append(view.loaded, url)
}

func (view *testWebView) LoadHTML(html, baseURL string) {
	view.loaded = append(view.loaded, baseURL)
}

func (view *testWebView) Reload()                 {}
func (view *testWebView) Back()                   {}
func (view *testWebView) Forward()                {}
func (view *testWebView) Eval(script string)      {}
func (view *testWebView) PostMessage(text string) {}
func (view *testWebView) Focus()                  {}
func (view *testWebView) Title() string           { return view.title }
func (view *testWebView) CanGoBack() bool         { return view.canGoBack }
func (view *testWebView) CanGoForward() bool      { return view.canGoForward }
func (view *testWebView) IsLoading() bool         { return view.loading }
func (view *testWebView) ProcessFailure() platform.WebProcessFailure {
	return view.failure
}
func (view *testWebView) Close() {}

func TestAPageReportsItsOwnState(t *testing.T) {
	page := &testWebView{title: "Settings", canGoBack: true, loading: true}
	host := &WebHost{native: &platform.WebHost{Open: func(platform.WebViewConfig) (platform.WebView, error) {
		return page, nil
	}}}
	view, err := host.Open(WebViewConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Title() != "Settings" || !view.CanGoBack() || view.CanGoForward() || !view.IsLoading() {
		t.Fatalf("title=%q back=%v forward=%v loading=%v, want the page's own state",
			view.Title(), view.CanGoBack(), view.CanGoForward(), view.IsLoading())
	}
	// The state is read from the page each time, so what the page reports later is what the
	// application sees.
	page.title, page.canGoBack, page.canGoForward, page.loading = "", false, true, false
	if view.Title() != "" || view.CanGoBack() || !view.CanGoForward() || view.IsLoading() {
		t.Fatalf("title=%q back=%v forward=%v loading=%v, want the page's new state",
			view.Title(), view.CanGoBack(), view.CanGoForward(), view.IsLoading())
	}
	view.Load("https://example.com/next")
	if len(page.loaded) != 1 || page.loaded[0] != "https://example.com/next" {
		t.Fatalf("the page got %q", page.loaded)
	}
}

func TestALoadReportCarriesTheTitleAndTheFailure(t *testing.T) {
	var report func(platform.WebLoad)
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		report = config.OnLoad
		return &testWebView{}, nil
	}}}
	var loads []WebLoad
	if _, err := host.Open(WebViewConfig{OnLoad: func(load WebLoad) { loads = append(loads, load) }}); err != nil {
		t.Fatal(err)
	}
	if report == nil {
		t.Fatal("the platform got no load callback")
	}
	report(platform.WebLoad{Phase: platform.WebLoadFinished, URL: "https://example.com/", Title: "Example Domain"})
	if len(loads) != 1 {
		t.Fatalf("a load that finished reported %d times", len(loads))
	}
	if got := loads[0]; got.Phase != WebLoadFinished || got.URL != "https://example.com/" ||
		got.Title != "Example Domain" || got.Code != WebLoadNoError || got.Description != "" {
		t.Fatalf("a load that finished = %+v", got)
	}
	report(platform.WebLoad{
		Phase: platform.WebLoadFinished, URL: "https://example.com/missing", Title: "Error",
		Code: platform.WebLoadHostNotFound, Description: "A server with the specified hostname could not be found.",
	})
	if len(loads) != 2 {
		t.Fatalf("a load that failed reported after %d loads", len(loads))
	}
	if got := loads[1]; got.Title != "Error" || got.Code != WebLoadHostNotFound ||
		got.Description != "A server with the specified hostname could not be found." {
		t.Fatalf("a load that failed = %+v, want the title and the engine's reason", got)
	}
}

func TestAPartitionReachesThePlatformFoldedToLowerCase(t *testing.T) {
	var opened platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{Partition: "Workspace-1"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	// Windows maps a WebView2 profile name to a folder that ignores case, so a name is folded before
	// any platform sees it: two names that differ only in case are one store everywhere.
	if opened.Partition != "workspace-1" {
		t.Fatalf("the platform got partition %q, want it folded", opened.Partition)
	}
}

// A page that names no partition asks the platform for nothing it did not ask for before, down to
// every field of the configuration: a field added later that such a page leaves at its zero value
// must stay there, or the store of every page in the application changes with it.
// What a page reads of its own address starts with what PageURL says, whatever the system.
func TestPageURLNamesTheAddressAPageHas(t *testing.T) {
	scheme := &WebScheme{Name: "test-app"}
	address := "test-app://host/a/index.html?b#c"
	got := scheme.PageURL(address)
	if runtime.GOOS == "windows" {
		if !strings.HasPrefix(got, "https://") || !strings.HasSuffix(got, "/a/index.html?b#c") {
			t.Fatalf("PageURL = %q", got)
		}
	} else if got != address {
		t.Fatalf("PageURL = %q, want %q", got, address)
	}
	if got := scheme.PageURL("https://example.com/"); got != "https://example.com/" {
		t.Fatalf("an address of another scheme became %q", got)
	}
}

func TestAPageWithoutAPartitionAsksForNoStore(t *testing.T) {
	var opened platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = config
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{URL: "https://example.com/"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	want := platform.WebViewConfig{ID: 1, URL: "https://example.com/"}
	if !reflect.DeepEqual(opened, want) {
		t.Fatalf("the platform got %+v, want %+v", opened, want)
	}
}

func TestAPartitionNameIsOneEveryEngineAccepts(t *testing.T) {
	accepted := []string{
		"a",
		"workspace-1",
		"Acct@Home",
		"12#ab$cd(ef)+gh_ij~kl.mn",
		"with a space",
		strings.Repeat("n", 64),
	}
	refused := []string{
		strings.Repeat("n", 65),
		"trailing.",
		"trailing ",
		"slash/name",
		"back\\slash",
		"colon:name",
		"star*name",
		"quote\"name",
		"ümlaut",
	}
	for _, name := range accepted {
		if _, err := partitionName(name); err != nil {
			t.Fatalf("partition %q was refused: %v", name, err)
		}
	}
	for _, name := range refused {
		if _, err := partitionName(name); err == nil {
			t.Fatalf("partition %q was accepted", name)
		}
	}
	if name, err := partitionName(""); err != nil || name != "" {
		t.Fatalf("no partition = %q, %v", name, err)
	}
}

// A name WebView2 would refuse is refused before the platform is asked, on every platform, rather than
// failing late on one engine and meaning something else on another.
func TestARefusedPartitionNameNeverReachesThePlatform(t *testing.T) {
	asked := false
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		asked = true
		return nil, platform.ErrWebViewUnsupported
	}}}
	if _, err := host.Open(WebViewConfig{URL: "https://example.com/", Partition: strings.Repeat("n", 65)}); err == nil || errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want the name refused by the application", err)
	}
	if asked {
		t.Fatal("the platform was asked to open a page whose partition name was refused")
	}
}

func TestAPageWhoseProcessIsGoneReachesTheApplication(t *testing.T) {
	var report func(platform.WebProcessFailure)
	page := &testWebView{}
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		report = config.OnProcessFailed
		return page, nil
	}}}
	var failures []WebProcessFailure
	view, err := host.Open(WebViewConfig{OnProcessFailed: func(failure WebProcessFailure) {
		failures = append(failures, failure)
	}})
	if err != nil {
		t.Fatal(err)
	}
	if report == nil {
		t.Fatal("the platform got no process failure callback")
	}
	report(platform.WebProcessKilled)
	if len(failures) != 1 || failures[0] != WebProcessKilled {
		t.Fatalf("a page the system stopped reported %v, want it named", failures)
	}
	// The page answers the same question afterwards, read from the page each time.
	page.failure = platform.WebProcessKilled
	if !view.IsCrashed() || view.ProcessFailure() != WebProcessKilled {
		t.Fatalf("crashed=%v failure=%v, want the page's own state", view.IsCrashed(), view.ProcessFailure())
	}
	// The process a page has again is not the one it lost.
	page.failure = platform.WebProcessNoFailure
	if view.IsCrashed() || view.ProcessFailure() != WebProcessNoFailure {
		t.Fatalf("crashed=%v failure=%v, want a page with its process", view.IsCrashed(), view.ProcessFailure())
	}
}

func TestAPageNobodyWatchesForFailureGivesThePlatformNone(t *testing.T) {
	var got platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		got = config
		return &testWebView{}, nil
	}}}
	if _, err := host.Open(WebViewConfig{}); err != nil {
		t.Fatal(err)
	}
	if got.OnProcessFailed != nil {
		t.Fatal("an application that set no OnProcessFailed got one")
	}
}

func TestWebViewUserAgentSuffixIsPerPageAndValidated(t *testing.T) {
	var opened []platform.WebViewConfig
	host := &WebHost{native: &platform.WebHost{Open: func(config platform.WebViewConfig) (platform.WebView, error) {
		opened = append(opened, config)
		return nil, platform.ErrWebViewUnsupported
	}}}
	for _, suffix := range []string{"ExampleDesktop/1.0", ""} {
		if _, err := host.Open(WebViewConfig{URL: "https://example.com/", UserAgentSuffix: suffix}); !errors.Is(err, ErrUnsupported) {
			t.Fatal(err)
		}
	}
	if len(opened) != 2 || opened[0].UserAgentSuffix != "ExampleDesktop/1.0" || opened[1].UserAgentSuffix != "" {
		t.Fatal("user agent suffix leaked between pages")
	}
	for _, suffix := range []string{"app\r\nInjected: yes", "app\x00", "app\x7f", "\u4e2d"} {
		if _, err := host.Open(WebViewConfig{UserAgentSuffix: suffix}); err == nil || errors.Is(err, ErrUnsupported) {
			t.Fatal("invalid user agent suffix reached the platform")
		}
	}
	if len(opened) != 2 {
		t.Fatal("invalid suffix opened a native page")
	}
}
