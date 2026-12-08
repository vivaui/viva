package platform

import (
	"slices"
	"testing"
	"time"
)

func TestFilterWebCookiesFollowsRFC6265(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	store := []WebCookie{
		{
			Name:     "host_only",
			Value:    "v1",
			Domain:   "example.com",
			Path:     "/",
			HostOnly: true,
			HTTPOnly: true,
			SameSite: WebCookieSameSiteLax,
		},
		{
			Name:     "domain_wide",
			Value:    "v2",
			Domain:   ".example.com",
			Path:     "/",
			HostOnly: false,
			SameSite: WebCookieSameSiteNone,
		},
		{
			Name:     "secure_only",
			Value:    "v3",
			Domain:   ".example.com",
			Path:     "/",
			HostOnly: false,
			Secure:   true,
			HTTPOnly: true,
			SameSite: WebCookieSameSiteStrict,
			Expires:  now.Add(time.Hour),
		},
		{
			Name:     "expired",
			Value:    "v4",
			Domain:   ".example.com",
			Path:     "/",
			HostOnly: false,
			Expires:  now.Add(-time.Second),
		},
		{
			Name:     "expired_exact",
			Value:    "v4b",
			Domain:   ".example.com",
			Path:     "/",
			HostOnly: false,
			Expires:  now,
		},
		{
			Name:     "scoped_path",
			Value:    "v5",
			Domain:   "example.com",
			Path:     "/app",
			HostOnly: true,
		},
		{
			Name:     "ip_domain_cookie",
			Value:    "v6",
			Domain:   ".1",
			Path:     "/",
			HostOnly: false,
		},
		{
			Name:     "ip_exact",
			Value:    "v7",
			Domain:   "127.0.0.1",
			Path:     "/",
			HostOnly: true,
		},
	}

	names := func(cookies []WebCookie) []string {
		out := make([]string, len(cookies))
		for i, c := range cookies {
			out[i] = c.Name
		}
		return out
	}

	cases := []struct {
		name string
		url  string
		want []string
	}{
		{
			name: "empty URL returns all non-expired cookies",
			url:  "",
			want: []string{"host_only", "domain_wide", "secure_only", "scoped_path", "ip_domain_cookie", "ip_exact"},
		},
		{
			name: "https exact host gets host-only, domain, and secure",
			url:  "https://example.com/",
			want: []string{"host_only", "domain_wide", "secure_only"},
		},
		{
			name: "https subdomain excludes host-only cookie",
			url:  "https://sub.example.com/",
			want: []string{"domain_wide", "secure_only"},
		},
		{
			name: "http excludes Secure cookies",
			url:  "http://example.com/",
			want: []string{"host_only", "domain_wide"},
		},
		{
			name: "http subdomain excludes both host-only and Secure",
			url:  "http://sub.example.com/",
			want: []string{"domain_wide"},
		},
		{
			name: "wss allows Secure cookies",
			url:  "wss://sub.example.com/ws",
			want: []string{"domain_wide", "secure_only"},
		},
		{
			name: "unrelated suffix domain does not match",
			url:  "https://notexample.com/",
			want: []string{},
		},
		{
			name: "path boundary matches exact and child but not sibling prefix",
			url:  "https://example.com/app/inbox",
			want: []string{"host_only", "domain_wide", "secure_only", "scoped_path"},
		},
		{
			name: "path boundary rejects /apple for /app cookie",
			url:  "https://example.com/apple",
			want: []string{"host_only", "domain_wide", "secure_only"},
		},
		{
			name: "IP address matches exact host-only but never domain suffix",
			url:  "http://127.0.0.1:8080/",
			want: []string{"ip_exact"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FilterWebCookies(store, tc.url, now)
			if err != nil {
				t.Fatalf("FilterWebCookies(%q) error = %v", tc.url, err)
			}
			if got == nil {
				t.Fatalf("FilterWebCookies(%q) returned nil slice, want non-nil", tc.url)
			}
			if gotNames := names(got); !slices.Equal(gotNames, tc.want) {
				t.Fatalf("FilterWebCookies(%q) = %v, want %v", tc.url, gotNames, tc.want)
			}
		})
	}

	if _, err := FilterWebCookies(store, "not-a-valid-url", now); err == nil {
		t.Fatal("FilterWebCookies accepted URL without scheme/host")
	}
}
