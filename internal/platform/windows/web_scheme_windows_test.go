package windows

import (
	"net/url"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestWebSchemeResourcesKeepTheirPaths(t *testing.T) {
	page := &windowsWeb{config: platform.WebViewConfig{Scheme: &platform.WebScheme{Name: "test-app"}}}
	for _, entry := range []string{"index.html", "ui/index.html", "ui/nested/index.html"} {
		base, err := url.Parse(page.mapAddress("test-app://dev.test.plugin/" + entry))
		if err != nil {
			t.Fatal(err)
		}
		for _, reference := range []string{"/.host/bridge.js", "./main.js", "../shared/style.css"} {
			t.Run(entry+"/"+reference, func(t *testing.T) {
				resource, err := url.Parse(reference)
				if err != nil {
					t.Fatal(err)
				}
				original, err := url.Parse("test-app://dev.test.plugin/" + entry)
				if err != nil {
					t.Fatal(err)
				}
				want := original.ResolveReference(resource).String()
				got := page.appAddress(base.ResolveReference(resource).String())
				if got != want {
					t.Fatalf("resource %q resolved to %q, want %q", reference, got, want)
				}
			})
		}
	}
}

func TestWebSchemeHostsHaveSeparateOrigins(t *testing.T) {
	page := &windowsWeb{config: platform.WebViewConfig{Scheme: &platform.WebScheme{Name: "test-app"}}}
	first, err := url.Parse(page.mapAddress("test-app://dev.test.first/ui/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := url.Parse(page.mapAddress("test-app://dev.test.second/ui/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Host == second.Host {
		t.Fatalf("different custom-scheme hosts share the browser origin %q", first.Host)
	}
}
