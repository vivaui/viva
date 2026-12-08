package windows

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

func TestWindowsCookiesConvertAndFilterMatchesRFC6265(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	store := []platform.WebCookie{
		windowsCookieFromFields("host_only", "v1", "example.com", "/", -1, true, true, false, 1),
		windowsCookieFromFields("domain_wide", "v2", ".example.com", "/", -1, true, false, false, 0),
		windowsCookieFromFields("secure_only", "v3", ".example.com", "/", float64(now.Add(time.Hour).Unix()), false, true, true, 2),
		windowsCookieFromFields("expired", "v4", ".example.com", "/", float64(now.Add(-time.Minute).Unix()), false, false, false, 0),
	}

	names := func(cookies []platform.WebCookie) []string {
		out := make([]string, len(cookies))
		for i, c := range cookies {
			out[i] = c.Name
		}
		return out
	}

	httpsRoot, err := platform.FilterWebCookies(store, "https://example.com/", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(httpsRoot); !slices.Equal(got, []string{"host_only", "domain_wide", "secure_only"}) {
		t.Fatalf("https://example.com/ = %v", got)
	}
	if !httpsRoot[0].HostOnly || !httpsRoot[0].HTTPOnly || httpsRoot[0].SameSite != platform.WebCookieSameSiteLax || !httpsRoot[0].Expires.IsZero() {
		t.Fatalf("host_only attributes = %+v", httpsRoot[0])
	}
	if !httpsRoot[2].Secure || !httpsRoot[2].HTTPOnly || httpsRoot[2].SameSite != platform.WebCookieSameSiteStrict || !httpsRoot[2].Expires.Equal(now.Add(time.Hour)) {
		t.Fatalf("secure_only attributes = %+v", httpsRoot[2])
	}

	httpsSub, err := platform.FilterWebCookies(store, "https://sub.example.com/", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(httpsSub); !slices.Equal(got, []string{"domain_wide", "secure_only"}) {
		t.Fatalf("https://sub.example.com/ = %v, want host-only excluded", got)
	}

	httpRoot, err := platform.FilterWebCookies(store, "http://example.com/", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(httpRoot); !slices.Equal(got, []string{"host_only", "domain_wide"}) {
		t.Fatalf("http://example.com/ = %v, want Secure excluded", got)
	}

	all, err := platform.FilterWebCookies(store, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(all); !slices.Equal(got, []string{"host_only", "domain_wide", "secure_only"}) {
		t.Fatalf("empty URL = %v, want expired excluded", got)
	}
}

func TestWindowsCookiesRejectsClosedAndCancelsPendingOnClose(t *testing.T) {
	closed := &windowsWeb{closed: true}
	called := false
	if err := closed.Cookies("", func([]platform.WebCookie, error) { called = true }); !errors.Is(err, platform.ErrWebViewClosed) || called {
		t.Fatalf("closed Cookies = %v (called=%v), want ErrWebViewClosed", err, called)
	}
	if err := closed.Cookies("", nil); err == nil {
		t.Fatal("nil callback Cookies = nil, want error")
	}

	// Closing a page while Cookies is queued delivers ErrWebViewClosed once.
	page := &windowsWeb{host: &webHost{pages: map[uint32]*windowsWeb{}}}
	if err := page.Cookies("not-a-url", func([]platform.WebCookie, error) { called = true }); err == nil || called {
		t.Fatalf("invalid URL Cookies = %v (called=%v), want error", err, called)
	}
	var calls int
	var gotErr error
	if err := page.Cookies("https://example.com/", func(_ []platform.WebCookie, err error) {
		calls++
		gotErr = err
	}); err != nil {
		t.Fatalf("queued Cookies = %v", err)
	}
	page.Close()
	if calls != 1 || !errors.Is(gotErr, platform.ErrWebViewClosed) {
		t.Fatalf("pending Cookies on Close: calls=%d, err=%v; want 1, ErrWebViewClosed", calls, gotErr)
	}
}
