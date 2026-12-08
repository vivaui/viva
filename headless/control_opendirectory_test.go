//go:build darwin || windows || linux || viva_host

package headless

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestOpenDirectoryControlQueuesPathAndCancel(t *testing.T) {
	session, err := Open(app.Config{}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	reply, _ := execute(session, `opendirectory "/tmp/project folder"`)
	if reply != "ok\n" {
		t.Fatalf("path reply = %q", reply)
	}
	path, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: "Project"})
	if err != nil || path != "/tmp/project folder" {
		t.Fatalf("OpenDirectory = %q, %v", path, err)
	}

	reply, _ = execute(session, "opendirectory cancel")
	if reply != "ok\n" {
		t.Fatalf("cancel reply = %q", reply)
	}
	if _, err := app.OpenDirectory(app.OpenDirectoryOptions{}); !errors.Is(err, app.ErrCanceled) {
		t.Fatalf("canceled OpenDirectory error = %v", err)
	}

	reply, _ = execute(session, "opendirectory")
	if !strings.HasPrefix(reply, "error opendirectory needs") {
		t.Fatalf("missing argument reply = %q", reply)
	}
}

func TestOpenDirectoriesControlQueuesSeveralFolders(t *testing.T) {
	session, err := Open(app.Config{}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	reply, _ := execute(session, `opendirectories "/tmp/项目 A" "/tmp/B"`)
	if reply != "ok\n" {
		t.Fatalf("queue directories: %q", reply)
	}
	paths, err := app.OpenDirectories(app.OpenDirectoryOptions{})
	if err != nil || !slices.Equal(paths, []string{"/tmp/项目 A", "/tmp/B"}) {
		t.Fatalf("selected directories = %q, %v", paths, err)
	}
	execute(session, "opendirectories cancel")
	if _, err := app.OpenDirectories(app.OpenDirectoryOptions{}); !errors.Is(err, app.ErrCanceled) {
		t.Fatalf("canceled picker = %v", err)
	}
}
