package app

import (
	"path/filepath"
	"testing"
)

func TestAnAppImageIsStartedAgainByItsFile(t *testing.T) {
	mount := filepath.FromSlash("/tmp/.mount_App123")
	inside := filepath.Join(mount, "usr", "bin", "app")
	image := filepath.FromSlash("/home/user/App.AppImage")
	for _, c := range []struct{ executable, image, mount, want string }{
		{inside, image, mount, image},
		{inside, image, mount + string(filepath.Separator), image},
		{inside, "", mount, inside},
		{inside, image, "", inside},
		// Started by another AppImage, whose variables it has inherited.
		{filepath.FromSlash("/usr/bin/app"), image, mount, filepath.FromSlash("/usr/bin/app")},
		{mount + "4/app", image, mount, mount + "4/app"},
	} {
		if got := startedFrom(c.executable, c.image, c.mount); got != c.want {
			t.Errorf("startedFrom(%q, %q, %q) = %q, want %q", c.executable, c.image, c.mount, got, c.want)
		}
	}
}
