//go:build darwin

package app

import "syscall"

// threadID is the kernel's id of the calling thread: what tells the window
// thread from any other. The XNU system call thread_selfid (372) takes no
// argument and needs no libc, so it is the one call a framework makes on the
// thread it is asked about.
func threadID() int64 {
	id, _, errno := syscall.RawSyscall(372, 0, 0, 0)
	if errno != 0 {
		return -1
	}
	return int64(id)
}
