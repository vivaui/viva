package platform

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// WebCookieSameSite is the SameSite attribute of an HTTP cookie.
type WebCookieSameSite uint8

const (
	// WebCookieSameSiteNone allows the cookie on cross-site requests.
	WebCookieSameSiteNone WebCookieSameSite = iota
	// WebCookieSameSiteLax withholds the cookie on cross-site subrequests but sends it on top-level navigations.
	WebCookieSameSiteLax
	// WebCookieSameSiteStrict sends the cookie only on same-site requests.
	WebCookieSameSiteStrict
)

// WebCookie is one HTTP cookie stored by a web engine's data store.
//
// Value often carries a session token or other authentication credential and
// must not be logged or written to diagnostics.
type WebCookie struct {
	Name   string
	Value  string // Credential; do not log.
	Domain string
	Path   string
	// Expires is the cookie's UTC expiration time, or the zero time for a
	// session cookie that has no explicit expiration.
	Expires time.Time
	// HostOnly is true when the cookie was set without a Domain attribute and
	// matches only its exact host (not subdomains).
	HostOnly bool
	Secure   bool
	HTTPOnly bool
	SameSite WebCookieSameSite
}

// WebCookies is the optional part of a WebView that can read HTTP cookies
// (including HttpOnly cookies) from the page's data store. Cookies runs on the
// window thread: a non-nil returned error rejects the request without calling
// done; an accepted request invokes done once on the window thread with either
// the matching cookies (an empty slice when none match) or an error.
type WebCookies interface {
	Cookies(url string, done func([]WebCookie, error)) error
}

// ParseCookieFilterURL validates a cookie query URL and returns its lowercased
// scheme, lowercased host (without port), and normalized path. An empty rawURL
// is valid and means "do not filter by URL".
func ParseCookieFilterURL(rawURL string) (scheme, host, reqPath string, err error) {
	if rawURL == "" {
		return "", "", "", nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "", fmt.Errorf("platform: invalid cookie filter url: %w", err)
	}
	scheme = strings.ToLower(parsed.Scheme)
	host = strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if scheme == "" || host == "" {
		return "", "", "", fmt.Errorf("platform: cookie filter url requires scheme and host")
	}
	reqPath = parsed.Path
	if reqPath == "" {
		reqPath = "/"
	}
	return scheme, host, reqPath, nil
}

// FilterWebCookies filters cookies according to RFC 6265 expiry, Secure-scheme,
// host-only/domain, and path matching rules. Expired cookies (Expires <= now)
// are excluded whether rawURL is empty or not. The returned slice is non-nil on
// success so callers can distinguish an empty store from an error.
func FilterWebCookies(cookies []WebCookie, rawURL string, now time.Time) ([]WebCookie, error) {
	scheme, host, reqPath, err := ParseCookieFilterURL(rawURL)
	if err != nil {
		return nil, err
	}
	matched := make([]WebCookie, 0, len(cookies))
	for _, cookie := range cookies {
		if !cookie.Expires.IsZero() && !cookie.Expires.After(now) {
			continue
		}
		if rawURL != "" && !cookieMatchesURL(cookie, scheme, host, reqPath) {
			continue
		}
		matched = append(matched, cookie)
	}
	return matched, nil
}

func cookieMatchesURL(cookie WebCookie, scheme, host, reqPath string) bool {
	if cookie.Secure && scheme != "https" && scheme != "wss" {
		return false
	}
	rawDomain := strings.ToLower(strings.TrimSuffix(cookie.Domain, "."))
	if rawDomain == "" {
		return false
	}
	hostOnly := cookie.HostOnly || !strings.HasPrefix(rawDomain, ".")
	domain := strings.TrimPrefix(rawDomain, ".")
	if domain == "" {
		return false
	}
	if hostOnly {
		if host != domain {
			return false
		}
	} else {
		if host != domain {
			if isIPHost(host) || !strings.HasSuffix(host, "."+domain) {
				return false
			}
		}
	}
	return cookiePathMatches(cookie.Path, reqPath)
}

// cookiePathMatches implements RFC 6265 section 5.1.4 path matching.
func cookiePathMatches(cookiePath, reqPath string) bool {
	if cookiePath == "" || cookiePath == "/" {
		return true
	}
	if reqPath == "" {
		return false
	}
	if reqPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(reqPath, cookiePath) {
		return false
	}
	if strings.HasSuffix(cookiePath, "/") {
		return true
	}
	return reqPath[len(cookiePath)] == '/'
}

// isIPHost reports whether host is an IPv4 or IPv6 literal (RFC 6265 section
// 5.1.3 forbids domain-suffix matching against IP addresses).
func isIPHost(host string) bool {
	if strings.ContainsRune(host, ':') {
		return true
	}
	parts := 0
	value := 0
	digits := 0
	for index := 0; index <= len(host); index++ {
		if index == len(host) || host[index] == '.' {
			if digits == 0 || value > 255 {
				return false
			}
			parts++
			value = 0
			digits = 0
			continue
		}
		ch := host[index]
		if ch < '0' || ch > '9' {
			return false
		}
		value = value*10 + int(ch-'0')
		digits++
	}
	return parts == 4
}
