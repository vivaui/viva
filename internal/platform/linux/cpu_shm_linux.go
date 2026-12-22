//go:build !android

package linux

import (
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

// xImageSegment is one window's optional MIT-SHM 1.2 transfer buffer.
// Checked puts fence the server's read before the next write. Failure at
// any step sends the same damage by regular PutImage on this connection.
type xImageSegment struct {
	library uintptr
	id      uint32
	pixels  []byte
	attach  func(uintptr, uint32, int32, uint8) xcbVoidCookie
	detach  func(uintptr, uint32) xcbVoidCookie
	put     func(uintptr, uint32, uint32, uint16, uint16, uint16, uint16, uint16, uint16, int16, int16, uint8, uint8, uint8, uint32, uint32) xcbVoidCookie
}

func openImageSegment(win *window) *xImageSegment {
	if win.api.fileDescriptor == nil {
		return nil
	}
	peer, err := syscall.Getpeername(int(win.api.fileDescriptor(win.connection)))
	if _, local := peer.(*syscall.SockaddrUnix); err != nil || !local {
		return nil
	}
	lib, err := purego.Dlopen("libxcb-shm.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	seg := &xImageSegment{library: lib}
	if !seg.bind(win) {
		purego.Dlclose(lib)
		return nil
	}
	return seg
}

func (seg *xImageSegment) bind(win *window) bool {
	// Sending an extension request before checking presence can close XCB.
	id, err := purego.Dlsym(seg.library, "xcb_shm_id")
	if err != nil {
		return false
	}
	var extension func(uintptr, uintptr) *xcbExtensionReply
	purego.RegisterLibFunc(&extension, win.api.library, "xcb_get_extension_data")
	if ext := extension(win.connection, id); ext == nil || ext.Present == 0 {
		return false
	}
	type versionReply struct {
		Header       [8]byte
		Major, Minor uint16
	}
	var query func(uintptr) xcbVoidCookie
	var reply func(uintptr, xcbVoidCookie, *unsafe.Pointer) *versionReply
	for _, binding := range []struct {
		name string
		fn   any
	}{
		{"xcb_shm_query_version", &query}, {"xcb_shm_query_version_reply", &reply},
		{"xcb_shm_attach_fd_checked", &seg.attach}, {"xcb_shm_detach", &seg.detach},
		{"xcb_shm_put_image_checked", &seg.put},
	} {
		sym, err := purego.Dlsym(seg.library, binding.name)
		if err != nil {
			return false
		}
		purego.RegisterFunc(binding.fn, sym)
	}
	var nativeError unsafe.Pointer
	v := reply(win.connection, query(win.connection), &nativeError)
	if nativeError != nil {
		win.api.free(nativeError)
	}
	if v == nil {
		return false
	}
	defer win.api.free(unsafe.Pointer(v))
	return v.Major > 1 || v.Major == 1 && v.Minor >= 2
}

func (seg *xImageSegment) release(win *window) {
	if seg == nil || seg.pixels == nil {
		return
	}
	seg.detach(win.connection, seg.id)
	win.api.flush(win.connection)
	syscall.Munmap(seg.pixels)
	seg.pixels = nil
}

func (seg *xImageSegment) resize(win *window, need int) bool {
	if len(seg.pixels) >= need && len(seg.pixels) <= 4*need {
		return true
	}
	seg.release(win)
	// Round growth during live resize. The idle trim drops the entire mapping.
	const block = 1 << 20
	size := (need + block - 1) & -block
	name := []byte("viva-x11\x00")
	fd, _, errno := syscall.Syscall(sysMemfdCreate, uintptr(unsafe.Pointer(&name[0])), 1, 0) // MFD_CLOEXEC
	if errno != 0 {
		return false
	}
	if syscall.Ftruncate(int(fd), int64(size)) != nil {
		syscall.Close(int(fd))
		return false
	}
	mem, err := syscall.Mmap(int(fd), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		syscall.Close(int(fd))
		return false
	}
	seg.id = win.api.generateID(win.connection)
	// XCB takes ownership of fd. The server only reads the image.
	if err := win.checkRequest("attach shared image", seg.attach(win.connection, seg.id, int32(fd), 1)); err != nil {
		syscall.Munmap(mem)
		return false
	}
	seg.pixels = mem
	return true
}

func (r *cpuWindowRenderer) sharedImage(need int) []byte {
	// A short upload doesn't justify the round trip of a checked put.
	if need < 8*cpuImageStrip || r.noSHM {
		return nil
	}
	if r.shm == nil {
		r.shm = openImageSegment(r.win)
	}
	if r.shm == nil || !r.shm.resize(r.win, need) {
		r.disableSHM()
		return nil
	}
	return r.shm.pixels[:need]
}

func (r *cpuWindowRenderer) disableSHM() {
	r.noSHM = true
	if r.shm != nil {
		r.shm.release(r.win)
		purego.Dlclose(r.shm.library)
		r.shm = nil
	}
}
