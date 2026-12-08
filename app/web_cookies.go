package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// WebCookieSameSite is the SameSite attribute of an HTTP cookie.
type WebCookieSameSite = platform.WebCookieSameSite

const (
	WebCookieSameSiteNone   = platform.WebCookieSameSiteNone
	WebCookieSameSiteLax    = platform.WebCookieSameSiteLax
	WebCookieSameSiteStrict = platform.WebCookieSameSiteStrict
)

// WebCookie is one HTTP cookie stored by the web engine for a page's data store.
//
// Value often carries a session token or other authentication credential and
// must not be logged or exposed in diagnostics.
type WebCookie = platform.WebCookie

// Cookies asynchronously reads HTTP cookies (including HttpOnly cookies) from
// the page's data store.
//
// Platform support:
//   - macOS: supported via WKHTTPCookieStore.
//   - Windows: supported via WebView2 ICoreWebView2CookieManager.
//   - Linux, headless, and web: not supported; returns an error wrapping
//     ErrUnsupported without calling done.
//
// An empty url reads all non-expired cookies in the store; a non-empty url
// limits the result to cookies matching that address under standard RFC 6265
// host/domain, path, Secure-scheme, and expiry rules.
//
// A non-nil returned error rejects the request without calling done (for
// example on an unsupported platform, a nil callback, a closed view, or an
// invalid filter URL). An accepted request calls done once on the window thread
// with the matching cookies (an empty slice when none match) or an error if
// reading failed or the view closed before completion. Call it on the window
// thread.
func (view *WebView) Cookies(url string, done func([]WebCookie, error)) error {
	if done == nil {
		return fmt.Errorf("app: web cookies completion callback is required")
	}
	if view == nil || view.native == nil || view.closed {
		return fmt.Errorf("app: web view is closed")
	}
	if _, _, _, err := platform.ParseCookieFilterURL(url); err != nil {
		return err
	}
	reader, ok := view.native.(platform.WebCookies)
	if !ok {
		return fmt.Errorf("%w: web cookies", ErrUnsupported)
	}
	err := reader.Cookies(url, func(cookies []platform.WebCookie, err error) {
		done(cookies, webCookiesError(err))
	})
	return webCookiesError(err)
}

func webCookiesError(err error) error {
	if errors.Is(err, platform.ErrWebViewUnsupported) {
		return fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	return err
}
