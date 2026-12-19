//go:build !android

package linux

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/internal/dbus"
	"github.com/vivaui/viva/internal/platform"
)

func TestStatusIconFileLifecycle(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	services, _ := statusTestServices(t, watcherNames[0])
	status, err := services.AddStatusItem(platform.StatusItemConfig{Icon: statusTestIcon()})
	if err != nil {
		t.Fatal(err)
	}
	item := status.(*linuxStatusItem)
	readIcon := func() string {
		t.Helper()
		var e dbus.Encoder
		item.writeProperty(&e, "IconName")
		d := dbus.NewDecoder(e.Bytes())
		if d.Signature() != "s" {
			t.Fatal("IconName is not a string")
		}
		path := d.String()
		if !filepath.IsAbs(path) {
			t.Fatalf("not an absolute icon path: %q", path)
		}
		return path
	}
	checkPixel := func(path string, want color.NRGBA) {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != want {
			t.Fatalf("pixel = %v, want %v", got, want)
		}
	}
	first := readIcon()
	checkPixel(first, color.NRGBA{10, 20, 30, 255})
	icon := platform.StatusIcon{Size: 1, RGBA: []byte{200, 100, 50, 128}}
	if err := item.SetIcon(icon); err != nil {
		t.Fatal(err)
	}
	second := readIcon()
	if first == second {
		t.Fatal("updated icon reuses a cached path")
	}
	checkPixel(second, color.NRGBA{200, 100, 50, 128})
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("old icon still exists: %v", err)
	}
	// A failed update must preserve the last advertised pixels and file.
	if err := item.SetIcon(platform.StatusIcon{}); err == nil {
		t.Fatal("invalid update succeeded")
	}
	if readIcon() != second || item.icon.Size != 1 {
		t.Fatal("failed update changed the icon")
	}
	item.Remove()
	services.drainStatusRemovals()
	if _, err := os.Stat(filepath.Dir(second)); !os.IsNotExist(err) {
		t.Fatalf("removed icon directory remains: %v", err)
	}
}

func TestStatusIconFileRemovedOnBusClose(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	services, _ := statusTestServices(t, watcherNames[0])
	status, err := services.AddStatusItem(platform.StatusItemConfig{Icon: statusTestIcon()})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(status.(*linuxStatusItem).iconFile)
	services.closeStatus()
	if err := status.SetIcon(statusTestIcon()); err == nil {
		t.Fatal("closed status item accepted an icon update")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("closed bus left icon directory: %v", err)
	}
}

func BenchmarkStatusIconFileUpdate(b *testing.B) {
	b.Setenv("XDG_RUNTIME_DIR", b.TempDir())
	item := &linuxStatusItem{}
	defer item.clearIconFile()
	icon := platform.StatusIcon{Size: 64, RGBA: make([]byte, 64*64*4)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := item.storeIcon(icon); err != nil {
			b.Fatal(err)
		}
	}
}
