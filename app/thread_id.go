package app

// ThreadID is the kernel's id of the calling thread: what a page's host gives it
// (ui.Host.ThreadID) so that a tracked value read or written off the window's
// thread is reported where it happens. It is 0 on a platform with no portable
// form of it, which turns that check off.
func ThreadID() int64 { return threadID() }
