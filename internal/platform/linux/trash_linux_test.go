//go:build linux && !android

package linux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An item trashed on the home volume can be put back: it lands under files/
// with an info file that names where it came from, and a second item of the
// same name does not overwrite the first.
func TestMoveToTrashKeepsWhatAFileManagerNeedsToRestore(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(data, "work dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var trashed []string
	for i := 0; i < 2; i++ {
		item := filepath.Join(dir, "notes.txt")
		if err := os.WriteFile(item, []byte{byte('a' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := MoveToTrash(item)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(item); !os.IsNotExist(err) {
			t.Fatalf("the item is still in place after trashing (%v)", err)
		}
		trashed = append(trashed, got)
	}
	if trashed[0] == trashed[1] {
		t.Fatalf("two items of one name share the trash name %q", trashed[0])
	}
	for i, got := range trashed {
		if filepath.Dir(got) != filepath.Join(data, "Trash", "files") {
			t.Fatalf("trashed to %q, not the home trash", got)
		}
		content, err := os.ReadFile(got)
		if err != nil || content[0] != byte('a'+i) {
			t.Fatalf("trash entry %q holds %q (%v)", got, content, err)
		}
		info, err := os.ReadFile(filepath.Join(data, "Trash", "info", filepath.Base(got)+".trashinfo"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(info), "[Trash Info]\n") ||
			!strings.Contains(string(info), "\nPath="+filepath.Join(data, "work%20dir", "notes.txt")+"\n") ||
			!strings.Contains(string(info), "\nDeletionDate=") {
			t.Fatalf("info file does not name the original place:\n%s", info)
		}
	}
}
