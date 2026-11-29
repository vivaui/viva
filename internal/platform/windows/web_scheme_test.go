package windows

import (
	"net/url"
	"strings"
	"testing"
)

func TestWebSchemeAddressesRoundTrip(t *testing.T) {
	for _, address := range []string{
		"test-app://dev.test.plugin/ui/index.html",
		"test-app://dev.test.plugin/",
		"test-app://dev.test.plugin/ui/",
		"test-app://dev.test.plugin/ui/%E4%B8%AD%E6%96%87%20file.js?version=a%2Fb#part%201",
		"test-app://dev.test.plugin/ui/a%2Fb%252Fc.js?empty=",
		"test-app://dev.test.plugin:8080/ui/index.html",
		"test-app://[::1]:8080/ui/index.html",
		"test-app:///ui/index.html",
		"test-app://" + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "/ui/index.html",
	} {
		t.Run(address, func(t *testing.T) {
			mapped := mapWebSchemeAddress("test-app", address)
			parsed, err := url.Parse(mapped)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Scheme != "https" || !strings.HasSuffix(parsed.Host, ".test-app"+webSchemeTLD) {
				t.Fatalf("custom URL did not map to a virtual HTTPS origin: %q", mapped)
			}
			for _, label := range strings.Split(parsed.Host, ".") {
				if len(label) > 63 {
					t.Fatalf("virtual host has a DNS label longer than 63 bytes: %q", mapped)
				}
			}
			if got := appWebSchemeAddress("test-app", mapped); got != address {
				t.Fatalf("round trip = %q, want %q", got, address)
			}
		})
	}
}

func TestWebSchemeResourcePathsDecodeOnce(t *testing.T) {
	for _, test := range []struct {
		path string
		want string
	}{
		{"/.host/bridge.js", ".host/bridge.js"},
		{"/ui/main.js?version=1#part", "ui/main.js"},
		{"/ui/%E4%B8%AD%E6%96%87%20file.js", "ui/中文 file.js"},
		{"/ui/a%2Fb%252Fc.js", "ui/a/b%2Fc.js"},
		{"/ui/", "ui/"},
		{"/", ""},
	} {
		t.Run(test.path, func(t *testing.T) {
			mapped := mapWebSchemeAddress("test-app", "test-app://dev.test.plugin"+test.path)
			if got, ok := webSchemeResourcePath("test-app", mapped); !ok || got != test.want {
				t.Fatalf("resource path = %q, %v; want %q, true", got, ok, test.want)
			}
		})
	}
}

func TestWebSchemeLeavesForeignAndMalformedAddressesAlone(t *testing.T) {
	mapped := mapWebSchemeAddress("test-app", "test-app://dev.test.plugin/ui/index.html")
	for _, address := range []string{
		"https://example.com/ui/index.html",
		"https://test-app.viva-app.invalid/dev.test.plugin/ui/index.html",
		"https://invalid!.test-app.viva-app.invalid/ui/index.html",
		strings.Replace(mapped, ".viva-app.invalid/", ".viva-app.invalid.example.com/", 1),
		strings.Replace(mapped, ".test-app.", ".other-app.", 1),
		strings.Replace(mapped, "https:", "http:", 1),
		"other-app://dev.test.plugin/ui/index.html",
		"test-app:opaque",
		"test-app://dev.test.plugin/%zz",
		"https://[broken/",
		"about:blank",
	} {
		t.Run(address, func(t *testing.T) {
			if got := mapWebSchemeAddress("test-app", address); got != address {
				t.Errorf("mapped foreign or malformed address to %q", got)
			}
			if got := appWebSchemeAddress("test-app", address); got != address {
				t.Errorf("unmapped foreign or malformed address to %q", got)
			}
			if path, ok := webSchemeResourcePath("test-app", address); ok {
				t.Errorf("served foreign or malformed address as %q", path)
			}
		})
	}
}
