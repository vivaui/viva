// Package winpayload installs the files of a staged Windows patch.
// Keep the file transaction independent of process and registry APIs.
package winpayload

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type change struct {
	name, backup string
}

// Replace keeps old files on the same volume until launch succeeds.
// On failure it restores files in reverse order before relaunching the old app.
func Replace(payload, directory, program string, launch func() error) error {
	err := replace(payload, directory, program, launch)
	if err != nil {
		return errors.Join(err, launch())
	}
	return nil
}

func replace(payload, directory, program string, launch func() error) (result error) {
	src, err := os.OpenRoot(payload)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Lstat(program)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid staged program %q", program)
	}
	dst, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer dst.Close()

	// Only discard obsolete backups after a successful installation.
	previous, err := fs.ReadDir(dst.FS(), ".")
	if err != nil {
		return err
	}
	backup := ".viva-update-" + rand.Text()
	if err := dst.Mkdir(backup, 0700); err != nil {
		return err
	}
	var changes []change
	defer func() {
		if result != nil {
			var restore error
			for _, c := range slices.Backward(changes) {
				var err error
				if c.backup != "" {
					err = dst.Rename(c.backup, c.name)
				} else {
					err = dst.Remove(c.name)
					if errors.Is(err, fs.ErrNotExist) {
						err = nil
					}
				}
				restore = errors.Join(restore, err)
			}
			if restore != nil {
				result = errors.Join(result, fmt.Errorf("restore from %s: %w", filepath.Join(directory, backup), restore))
				return
			}
		} else {
			for _, e := range previous {
				if e.IsDir() && strings.HasPrefix(e.Name(), ".viva-update-") {
					_ = dst.RemoveAll(e.Name())
				}
			}
		}
		_ = dst.RemoveAll(backup)
	}()
	err = fs.WalkDir(src.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		name, err := filepath.Localize(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(strings.ToLower(path), ".viva-update-") {
			return fmt.Errorf("reserved update path %q", path)
		}
		old, err := dst.Lstat(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if e.IsDir() {
			if old != nil {
				if !old.IsDir() {
					return fmt.Errorf("expected directory %q", name)
				}
				return nil
			}
			if err := dst.Mkdir(name, 0755); err != nil {
				return err
			}
			changes = append(changes, change{name: name})
			return nil
		}
		if !e.Type().IsRegular() || old != nil && !old.Mode().IsRegular() {
			return fmt.Errorf("expected regular file %q", name)
		}
		// Finish copying before moving the original out of the way.
		incoming := filepath.Join(backup, "incoming")
		if err := copyFile(src, dst, name, incoming); err != nil {
			return err
		}
		c := change{name: name}
		if old != nil {
			c.backup = filepath.Join(backup, "old", name)
			if err := dst.MkdirAll(filepath.Dir(c.backup), 0700); err != nil {
				return err
			}
			if err := dst.Rename(name, c.backup); err != nil {
				return err
			}
		}
		changes = append(changes, c)
		return dst.Rename(incoming, name)
	})
	if err != nil {
		return err
	}
	return launch()
}

func copyFile(src, dst *os.Root, name, incoming string) error {
	in, err := src.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := dst.OpenFile(incoming, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
