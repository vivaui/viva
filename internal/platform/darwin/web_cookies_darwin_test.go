//go:build darwin && !ios

package darwin

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

func TestDarwinCookiesDecodeAndFilterMatchesRFC6265(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	payload, err := json.Marshal([]map[string]any{
		{
			"name":        "host_only",
			"value":       "v1",
			"domain":      "example.com",
			"path":        "/",
			"hostOnly":    true,
			"secure":      false,
			"httpOnly":    true,
			"sessionOnly": true,
			"expiresUnix": 0.0,
			"sameSite":    1,
		},
		{
			"name":        "domain_wide",
			"value":       "v2",
			"domain":      ".example.com",
			"path":        "/",
			"hostOnly":    false,
			"secure":      false,
			"httpOnly":    false,
			"sessionOnly": true,
			"expiresUnix": 0.0,
			"sameSite":    0,
		},
		{
			"name":        "secure_only",
			"value":       "v3",
			"domain":      ".example.com",
			"path":        "/",
			"hostOnly":    false,
			"secure":      true,
			"httpOnly":    true,
			"sessionOnly": false,
			"expiresUnix": float64(now.Add(time.Hour).Unix()),
			"sameSite":    2,
		},
		{
			"name":        "expired",
			"value":       "v4",
			"domain":      ".example.com",
			"path":        "/",
			"hostOnly":    false,
			"secure":      false,
			"httpOnly":    false,
			"sessionOnly": false,
			"expiresUnix": float64(now.Add(-time.Minute).Unix()),
			"sameSite":    0,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	query := func(rawURL string) []platform.WebCookie {
		t.Helper()
		var got []platform.WebCookie
		var gotErr error
		darwinCookieMu.Lock()
		darwinCookieNext++
		reqID := darwinCookieNext
		darwinCookiePending[reqID] = darwinCookieRequest{
			url: rawURL,
			done: func(cookies []platform.WebCookie, err error) {
				got = cookies
				gotErr = err
			},
		}
		darwinCookieMu.Unlock()
		darwinCompleteCookies(reqID, payload, true, now)
		if gotErr != nil {
			t.Fatalf("Cookies(%q) err = %v", rawURL, gotErr)
		}
		return got
	}

	names := func(cookies []platform.WebCookie) []string {
		out := make([]string, len(cookies))
		for i, c := range cookies {
			out[i] = c.Name
		}
		return out
	}

	httpsRoot := query("https://example.com/")
	if got := names(httpsRoot); !slices.Equal(got, []string{"host_only", "domain_wide", "secure_only"}) {
		t.Fatalf("https://example.com/ = %v", got)
	}
	if !httpsRoot[0].HostOnly || !httpsRoot[0].HTTPOnly || httpsRoot[0].SameSite != platform.WebCookieSameSiteLax || !httpsRoot[0].Expires.IsZero() {
		t.Fatalf("host_only attributes = %+v", httpsRoot[0])
	}
	if !httpsRoot[2].Secure || !httpsRoot[2].HTTPOnly || httpsRoot[2].SameSite != platform.WebCookieSameSiteStrict || !httpsRoot[2].Expires.Equal(now.Add(time.Hour)) {
		t.Fatalf("secure_only attributes = %+v", httpsRoot[2])
	}

	if got := names(query("https://sub.example.com/")); !slices.Equal(got, []string{"domain_wide", "secure_only"}) {
		t.Fatalf("https://sub.example.com/ = %v, want host-only excluded", got)
	}
	if got := names(query("http://example.com/")); !slices.Equal(got, []string{"host_only", "domain_wide"}) {
		t.Fatalf("http://example.com/ = %v, want Secure excluded", got)
	}
	if got := names(query("")); !slices.Equal(got, []string{"host_only", "domain_wide", "secure_only"}) {
		t.Fatalf("empty URL = %v, want expired excluded", got)
	}
}

func TestDarwinCookiesRejectsClosedAndInvalidInputs(t *testing.T) {
	closed := &darwinWeb{closed: true}
	called := false
	if err := closed.Cookies("", func([]platform.WebCookie, error) { called = true }); !errors.Is(err, platform.ErrWebViewClosed) || called {
		t.Fatalf("closed Cookies = %v (called=%v), want ErrWebViewClosed", err, called)
	}
	if err := closed.Cookies("", nil); err == nil {
		t.Fatal("nil callback Cookies = nil, want error")
	}

	// Nil payload from native side delivers an error instead of looking like an empty store.
	var gotErr error
	darwinCookieMu.Lock()
	darwinCookieNext++
	reqID := darwinCookieNext
	darwinCookiePending[reqID] = darwinCookieRequest{
		done: func(_ []platform.WebCookie, err error) { gotErr = err },
	}
	darwinCookieMu.Unlock()
	darwinCompleteCookies(reqID, nil, false, time.Now())
	if gotErr == nil {
		t.Fatal("nil payload delivered nil error")
	}
}
