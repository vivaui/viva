//go:build linux

package app

import "syscall"

// threadID is the kernel's id of the calling thread: what tells the window
// thread from any other.
func threadID() int64 { return int64(syscall.Gettid()) }
