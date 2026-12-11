package windows

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestDesktopRecentCarriesTheExplicitAppIDWithoutWritingHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文 ' notes.md")
	if err := os.WriteFile(path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	identity := "Viva.DesktopIntegrationCI"
	err := noteRecentDocument(path, identity, func(kind uintptr, data unsafe.Pointer) {
		calls++
		runtime.GC()
		if kind != 5 {
			t.Errorf("explicit AppID used recent kind=%d, want SHARD_APPIDINFOIDLIST", kind)
			return
		}
		// SHARDAPPIDINFOIDLIST is exactly two pointers on every Windows ABI.
		info := *(*[2]uintptr)(data)
		if utf16PtrToString((*uint16)(pointer(info[1]))) != identity {
			t.Errorf("recent AppID=%q", utf16PtrToString((*uint16)(pointer(info[1]))))
		}
		var buffer [32768]uint16
		ok, _, err := shell.NewProc("SHGetPathFromIDListW").Call(info[0], uintptr(unsafe.Pointer(&buffer[0])))
		if ok == 0 {
			t.Errorf("recent PIDL path=%q err=%v", syscall.UTF16ToString(buffer[:]), err)
			return
		}
		assertDesktopFileIdentity(t, syscall.UTF16ToString(buffer[:]), path)
	})
	if err != nil || calls != 1 {
		t.Fatalf("recent notifications=%d err=%v", calls, err)
	}

	calls = 0
	if err := noteRecentDocument(path, "", func(uintptr, unsafe.Pointer) { calls++ }); err == nil {
		t.Fatal("recent document without an explicit app identity succeeded")
	}
	if calls != 0 {
		t.Fatalf("notified the shell %d times without an explicit app identity", calls)
	}
}
