//go:build !android

package linux

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	xcbXKBMajorVersion = 1
	xcbXKBMinorVersion = 0
)

type xcbXKBUseExtensionCookie struct {
	Sequence uint32
}

// xcbXKBUseExtensionReply is xcb_xkb_use_extension_reply_t.
type xcbXKBUseExtensionReply struct {
	ResponseType uint8
	Supported    uint8
	Sequence     uint16
	Length       uint32
	ServerMajor  uint16
	ServerMinor  uint16
	Pad          [20]byte
}

type xcbXKBAPI struct {
	library           uintptr
	identity          uintptr
	extensionData     func(uintptr, uintptr) *xcbExtensionReply
	useExtension      func(uintptr, uint16, uint16) xcbXKBUseExtensionCookie
	useExtensionReply func(uintptr, xcbXKBUseExtensionCookie, *unsafe.Pointer) *xcbXKBUseExtensionReply
}

// openXKB binds the optional XKB client library. If it or any required
// symbol is unavailable, X11 continues with its core XCB keyboard behavior.
func openXKB(xcb uintptr) *xcbXKBAPI {
	library, err := purego.Dlopen("libxcb-xkb.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	identity, err := purego.Dlsym(library, "xcb_xkb_id")
	if err != nil || identity == 0 {
		_ = purego.Dlclose(library)
		return nil
	}
	useExtension, err := purego.Dlsym(library, "xcb_xkb_use_extension")
	if err != nil || useExtension == 0 {
		_ = purego.Dlclose(library)
		return nil
	}
	useExtensionReply, err := purego.Dlsym(library, "xcb_xkb_use_extension_reply")
	if err != nil || useExtensionReply == 0 {
		_ = purego.Dlclose(library)
		return nil
	}

	api := &xcbXKBAPI{library: library, identity: identity}
	purego.RegisterLibFunc(&api.extensionData, xcb, "xcb_get_extension_data")
	purego.RegisterFunc(&api.useExtension, useExtension)
	purego.RegisterFunc(&api.useExtensionReply, useExtensionReply)
	return api
}

// negotiateXKB opts this XCB connection into XKB event-state semantics. The
// negotiation is optional: an unavailable library, extension, or compatible
// server version leaves the connection using its existing core behavior,
// where accurate multi-group input is not guaranteed.
func (api *xcbAPI) negotiateXKB(connection uintptr) bool {
	if api.xkb == nil {
		return false
	}
	// Sending UseExtension to a server without XKB closes the XCB connection.
	// The presence reply belongs to the connection's extension cache.
	if ext := api.xkb.extensionData(connection, api.xkb.identity); ext == nil || ext.Present == 0 {
		return false
	}
	cookie := api.xkb.useExtension(connection, xcbXKBMajorVersion, xcbXKBMinorVersion)
	var nativeError unsafe.Pointer
	reply := api.xkb.useExtensionReply(connection, cookie, &nativeError)
	if nativeError != nil {
		api.free(nativeError)
		if reply != nil {
			api.free(unsafe.Pointer(reply))
		}
		return false
	}
	if reply == nil {
		return false
	}
	defer api.free(unsafe.Pointer(reply))
	return reply.Supported != 0 && reply.ServerMajor == xcbXKBMajorVersion
}
