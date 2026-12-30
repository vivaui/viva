package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func testDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func validFeed() Feed {
	asset := func(goos, goarch, format string) Asset {
		return Asset{
			OS:     goos,
			Arch:   goarch,
			Format: format,
			URL:    "https://example.com/app-" + goos + "-" + goarch + "." + format,
			Size:   1024,
			SHA256: testDigest(goos + goarch + format),
		}
	}
	return Feed{
		Schema:  SchemaVersion,
		App:     "dev.viva.gallery",
		Channel: "stable",
		Expires: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
		Latest: Release{
			Version:  "1.4.2",
			Date:     time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC),
			NotesURL: "https://example.com/notes/1.4.2",
			MinOS:    map[string]string{"darwin": "12.0", "windows": "10.0", "linux": "0"},
			Assets: []Asset{
				asset("darwin", "arm64", FormatZIP),
				asset("windows", "amd64", FormatZIP),
				asset("windows", "amd64", FormatNSIS),
				asset("linux", "arm64", FormatTarGz),
				asset("linux", "loong64", FormatTarGz),
			},
		},
	}
}

func TestFeedValidates(t *testing.T) {
	if err := validFeed().validate(); err != nil {
		t.Fatalf("valid feed: %v", err)
	}
}

func TestFeedRefusesWhatItMustNotActOn(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Feed)
		want   string
	}{
		{"schema", func(feed *Feed) { feed.Schema = 2 }, "schema"},
		{"empty app", func(feed *Feed) { feed.App = "  " }, "app is empty"},
		{"channel space", func(feed *Feed) { feed.Channel = "a b" }, "channel"},
		{"version", func(feed *Feed) { feed.Latest.Version = "latest" }, "latest"},
		{"notes not https", func(feed *Feed) { feed.Latest.NotesURL = "http://example.com/notes" }, "notes_url"},
		{"no assets", func(feed *Feed) { feed.Latest.Assets = nil }, "no assets"},
		{"min_os", func(feed *Feed) { feed.Latest.MinOS["plan9"] = "1" }, "min_os"},
		{"expires before release", func(feed *Feed) { feed.Expires = feed.Latest.Date }, "expires"},
		{"unknown os", func(feed *Feed) { feed.Latest.Assets[0].OS = "plan9" }, "os"},
		{"unknown arch", func(feed *Feed) { feed.Latest.Assets[0].Arch = "riscv64" }, "arch"},
		{"unknown format", func(feed *Feed) { feed.Latest.Assets[0].Format = "dmg" }, "format"},
		{"asset not https", func(feed *Feed) { feed.Latest.Assets[0].URL = "http://example.com/a.zip" }, "https"},
		{"asset credentials", func(feed *Feed) { feed.Latest.Assets[0].URL = "https://user:pass@example.com/a.zip" }, "credentials"},
		{"zero size", func(feed *Feed) { feed.Latest.Assets[0].Size = 0 }, "size"},
		{"short digest", func(feed *Feed) { feed.Latest.Assets[0].SHA256 = "abc" }, "sha256"},
		{"bad digest", func(feed *Feed) { feed.Latest.Assets[0].SHA256 = strings.Repeat("g", 64) }, "sha256"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			feed := validFeed()
			test.mutate(&feed)
			err := feed.validate()
			if err == nil {
				t.Fatalf("validate accepted %s", test.name)
			}
			if !errors.Is(err, ErrManifest) {
				t.Errorf("error %v does not wrap ErrManifest", err)
			}
			if test.want != "" && !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not mention %q", err, test.want)
			}
		})
	}
}

func TestFeedRefusesADuplicateAsset(t *testing.T) {
	feed := validFeed()
	feed.Latest.Assets = append(feed.Latest.Assets, feed.Latest.Assets[0])
	if err := feed.validate(); !errors.Is(err, ErrManifest) {
		t.Errorf("error %v does not wrap ErrManifest", err)
	}
}

func TestFeedPicksOneArchivePerPlatform(t *testing.T) {
	feed := validFeed()
	tests := []struct {
		goos, goarch, format string
	}{
		{"darwin", "arm64", FormatZIP},
		{"windows", "amd64", FormatNSIS},
		{"linux", "arm64", FormatTarGz},
		{"linux", "loong64", FormatTarGz},
	}
	for _, test := range tests {
		asset, err := feed.Asset(test.goos, test.goarch)
		if err != nil {
			t.Fatalf("Asset(%q, %q): %v", test.goos, test.goarch, err)
		}
		if asset.Format != test.format {
			t.Errorf("Asset(%q, %q) chose %q, want %q", test.goos, test.goarch, asset.Format, test.format)
		}
	}
	if _, err := feed.Asset("darwin", "amd64"); !errors.Is(err, ErrNoAsset) {
		t.Errorf("missing darwin/amd64: error %v does not wrap ErrNoAsset", err)
	}
}

func TestFeedRefusesAFormatTheOperatingSystemDoesNotInstall(t *testing.T) {
	tests := []struct {
		name string
		os   string
		set  func(*Feed)
	}{
		{"darwin nsis", "darwin", func(feed *Feed) { feed.Latest.Assets[0].Format = FormatNSIS }},
		{"darwin deb", "darwin", func(feed *Feed) { feed.Latest.Assets[0].Format = FormatDeb }},
		{"darwin rpm", "darwin", func(feed *Feed) { feed.Latest.Assets[0].Format = FormatRPM }},
		{"windows tar", "windows", func(feed *Feed) { feed.Latest.Assets[1].Format = FormatTarGz }},
		{"windows deb", "windows", func(feed *Feed) { feed.Latest.Assets[1].Format = FormatDeb }},
		{"windows rpm", "windows", func(feed *Feed) { feed.Latest.Assets[1].Format = FormatRPM }},
		{"linux zip", "linux", func(feed *Feed) { feed.Latest.Assets[3].Format = FormatZIP }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			feed := validFeed()
			test.set(&feed)
			if err := feed.validate(); !errors.Is(err, ErrManifest) {
				t.Errorf("error %v does not wrap ErrManifest", err)
			}
		})
	}
}

func TestFeedAcceptsLinuxPackagesBesideTheArchive(t *testing.T) {
	feed := validFeed()
	for _, extra := range []Asset{
		{
			OS: "linux", Arch: "arm64", Format: FormatDeb,
			URL: "https://example.com/app-1.4.2-linux-arm64.deb", Size: 2048, SHA256: testDigest("deb"),
		},
		{
			OS: "linux", Arch: "arm64", Format: FormatRPM,
			URL: "https://example.com/app-1.4.2-1.aarch64.rpm", Size: 2048, SHA256: testDigest("rpm"),
		},
	} {
		feed.Latest.Assets = append(feed.Latest.Assets, extra)
	}
	if err := feed.validate(); err != nil {
		t.Fatalf("valid feed with Linux packages: %v", err)
	}
	asset, err := feed.Asset("linux", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if asset.Format != FormatTarGz {
		t.Errorf("chose %q, want %q", asset.Format, FormatTarGz)
	}
	for _, want := range []string{FormatDeb, FormatRPM} {
		var only []Asset
		for _, candidate := range feed.Latest.Assets {
			if candidate.OS == "linux" && candidate.Arch == "arm64" && candidate.Format == want {
				only = append(only, candidate)
			}
		}
		asset, err = (Feed{Latest: Release{Assets: only}}).Asset("linux", "arm64")
		if err != nil {
			t.Fatal(err)
		}
		if asset.Format != want {
			t.Errorf("chose %q, want %q", asset.Format, want)
		}
	}
}

func TestAssetPrefersThePlatformInstaller(t *testing.T) {
	feed := Feed{Latest: Release{Assets: []Asset{
		{OS: "darwin", Arch: "arm64", Format: FormatNSIS},
		{OS: "darwin", Arch: "arm64", Format: FormatZIP},
	}}}
	asset, err := feed.Asset("darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if asset.Format != FormatZIP {
		t.Errorf("chose %q, want %q", asset.Format, FormatZIP)
	}
}

func TestFeedWithoutExpiryNeverExpires(t *testing.T) {
	feed := validFeed()
	feed.Expires = time.Time{}
	if err := feed.validate(); err != nil {
		t.Fatalf("a feed with no expires: %v", err)
	}
}

func TestFeedAcceptsPatches(t *testing.T) {
	feed := validFeed()
	feed.Latest.Assets[0].Patches = []Patch{{
		FromVersion: "1.4.1", URL: "https://example.com/app.patch",
		Size: 4096, SHA256: testDigest("patch"),
	}}
	if err := feed.validate(); err != nil {
		t.Fatalf("valid feed: %v", err)
	}
	if patch, ok := feed.Latest.Assets[0].PatchFrom("1.4.1"); !ok || patch.FromVersion != "1.4.1" {
		t.Fatalf("PatchFrom = %+v, %v", patch, ok)
	}
	if _, ok := feed.Latest.Assets[0].PatchFrom("1.4.0"); ok {
		t.Error("PatchFrom found a patch for a version the feed does not offer")
	}
}

func TestFeedRefusesBadPatches(t *testing.T) {
	valid := func() Patch {
		return Patch{FromVersion: "1.4.1", URL: "https://example.com/app.patch", Size: 4096, SHA256: testDigest("patch")}
	}
	tests := map[string]func(*Patch){
		"plaintext":     func(p *Patch) { p.URL = "http://example.com/app.patch" },
		"no digest":     func(p *Patch) { p.SHA256 = "" },
		"uppercase":     func(p *Patch) { p.SHA256 = strings.ToUpper(p.SHA256) },
		"zero size":     func(p *Patch) { p.Size = 0 },
		"bad version":   func(p *Patch) { p.FromVersion = "1.4" },
		"empty version": func(p *Patch) { p.FromVersion = "" },
	}
	for name, change := range tests {
		patch := valid()
		change(&patch)
		feed := validFeed()
		feed.Latest.Assets[0].Patches = []Patch{patch}
		if err := feed.validate(); !errors.Is(err, ErrManifest) {
			t.Errorf("%s: err = %v, want ErrManifest", name, err)
		}
	}
	feed := validFeed()
	feed.Latest.Assets[0].Patches = []Patch{valid(), valid()}
	if err := feed.validate(); !errors.Is(err, ErrManifest) {
		t.Errorf("duplicate patches: err = %v, want ErrManifest", err)
	}
}
