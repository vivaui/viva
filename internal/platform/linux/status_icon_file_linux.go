//go:build !android

package linux

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/vivaui/viva/internal/platform"
)

// AppIndicator hosts load IconName from disk instead of reading IconPixmap.
// Publish a complete PNG before advertising its path. A new path on each
// update also invalidates hosts' image caches. The item owns the directory.
func (item *linuxStatusItem) storeIcon(icon platform.StatusIcon) error {
	dir := filepath.Dir(item.iconFile)
	if item.iconFile == "" {
		var err error
		dir, err = os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "viva-status-*")
		if err != nil {
			return fmt.Errorf("linux: create status icon directory: %w", err)
		}
	}
	file, err := os.CreateTemp(dir, "icon-*.png")
	if err == nil {
		pixels := &image.NRGBA{Pix: icon.RGBA, Stride: icon.Size * 4, Rect: image.Rect(0, 0, icon.Size, icon.Size)}
		err = png.Encode(file, pixels)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(file.Name())
		}
	}
	if err != nil {
		if item.iconFile == "" {
			os.Remove(dir)
		}
		return fmt.Errorf("linux: write status icon: %w", err)
	}
	old := item.iconFile
	item.iconFile = file.Name()
	if old != "" {
		os.Remove(old)
	}
	return nil
}

func (item *linuxStatusItem) clearIconFile() {
	if item.iconFile != "" {
		os.Remove(item.iconFile)
		os.Remove(filepath.Dir(item.iconFile))
		item.iconFile = ""
	}
}
