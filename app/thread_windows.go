//go:build windows

package app

import "syscall"

// threadID is the kernel's id of the calling thread: what tells the window
// thread from any other.
var currentThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")

func threadID() int64 {
	id, _, _ := currentThreadID.Call()
	return int64(id)
}
