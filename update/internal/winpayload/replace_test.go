package winpayload

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, dir, name, value string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != want {
		t.Fatalf("%s: got %q, %v; want %q", name, got, err, want)
	}
}

func TestReplace(t *testing.T) {
	for _, mode := range []string{"success", "failed launch", "partial copy", "missing executable"} {
		t.Run(mode, func(t *testing.T) {
			dst, src := t.TempDir(), t.TempDir()
			put(t, dst, "app.exe", "old")
			put(t, dst, "keep", "unchanged")
			if mode != "missing executable" {
				put(t, src, "app.exe", "new")
			}
			put(t, src, "lib/new.dll", "new")
			if mode == "partial copy" {
				put(t, dst, "z", "conflict")
				put(t, src, "z/late", "late")
			}
			calls := 0
			err := Replace(src, dst, "app.exe", func() error {
				calls++
				if mode == "success" || mode == "failed launch" && calls == 1 {
					check(t, dst, "app.exe", "new")
					check(t, dst, "lib/new.dll", "new")
					if mode == "failed launch" {
						return fs.ErrPermission
					}
				} else {
					check(t, dst, "app.exe", "old")
					if _, err := os.Stat(filepath.Join(dst, "lib")); !errors.Is(err, fs.ErrNotExist) {
						t.Fatalf("library survived rollback: %v", err)
					}
				}
				return nil
			})
			if (err == nil) != (mode == "success") {
				t.Fatalf("replace: %v", err)
			}
			if mode == "failed launch" {
				if calls != 2 || !errors.Is(err, fs.ErrPermission) {
					t.Fatalf("launches=%d error=%v", calls, err)
				}
			} else if calls != 1 {
				t.Fatalf("launches=%d", calls)
			}
			check(t, dst, "keep", "unchanged")
			if matches, err := filepath.Glob(filepath.Join(dst, ".viva-update-*")); err != nil || len(matches) != 0 {
				t.Fatalf("leftovers: %v %v", matches, err)
			}
		})
	}
}

func TestReplaceRefusesLinkedDirectory(t *testing.T) {
	dst, src, other := t.TempDir(), t.TempDir(), t.TempDir()
	put(t, dst, "app.exe", "old")
	put(t, src, "app.exe", "new")
	put(t, src, "lib/file", "new")
	put(t, other, "file", "outside")
	if err := os.Symlink(other, filepath.Join(dst, "lib")); err != nil {
		t.Skip(err)
	}
	if err := Replace(src, dst, "app.exe", func() error { return nil }); err == nil {
		t.Fatal("accepted linked destination")
	}
	check(t, other, "file", "outside")
	check(t, dst, "app.exe", "old")
}
