package windows

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWebViewPostsStringsThroughNativeMessages(t *testing.T) {
	type receiver struct {
		table    *[33]uintptr
		messages []string
	}
	var table [33]uintptr
	// ICoreWebView2::PostWebMessageAsJson receives one NUL-terminated JSON value.
	table[32] = syscall.NewCallback(func(this, data uintptr) uintptr {
		r := (*receiver)(pointer(this))
		r.messages = append(r.messages, windows.UTF16PtrToString((*uint16)(pointer(data))))
		return 0
	})
	// Accept ExecuteScript so a regression reports the missing messages.
	table[29] = syscall.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })
	r := receiver{table: &table}
	var pin runtime.Pinner
	pin.Pin(&r)
	defer pin.Unpin()

	page := windowsWeb{}
	want := []string{"", "\"\\\n中文\x00", strings.Repeat("ab", 64<<10)}
	for _, text := range want {
		page.PostMessage(text)
	}
	page.view = uintptr(unsafe.Pointer(&r))
	for _, action := range page.queued {
		action()
	}
	page.closed = true
	page.PostMessage("late")
	var got []string
	for _, raw := range r.messages {
		var text string
		if err := json.Unmarshal([]byte(raw), &text); err != nil {
			t.Fatal(err)
		}
		got = append(got, text)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("native messages differ in count, order or contents (got %d, want %d)", len(got), len(want))
	}
}
