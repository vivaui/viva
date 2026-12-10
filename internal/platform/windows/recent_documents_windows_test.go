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
	for _, identity := range []string{"", "Viva.DesktopIntegrationCI"} {
		calls := 0
		err := noteRecentDocument(path, identity, func(kind uintptr, data unsafe.Pointer) {
			calls++
			runtime.GC()
			if identity == "" {
				if kind != 3 || utf16PtrToString((*uint16)(data)) != path {
					t.Errorf("default identity recent kind=%d path=%q", kind, utf16PtrToString((*uint16)(data)))
				}
				return
			}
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
	}
}
