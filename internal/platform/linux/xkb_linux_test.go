//go:build !android

package linux

import (
	"testing"
	"unsafe"
)

func TestXKBUseExtensionABISizes(t *testing.T) {
	if got := unsafe.Sizeof(xcbXKBUseExtensionCookie{}); got != 4 {
		t.Fatalf("UseExtension cookie size = %d, want 4", got)
	}
	if got := unsafe.Sizeof(xcbXKBUseExtensionReply{}); got != 32 {
		t.Fatalf("UseExtension reply size = %d, want 32", got)
	}
}

func TestNegotiateXKB(t *testing.T) {
	tests := []struct {
		name      string
		reply     *xcbXKBUseExtensionReply
		replyNil  bool
		serverErr bool
		want      bool
		wantFrees int
	}{
		{name: "supported version 1.0", reply: &xcbXKBUseExtensionReply{Supported: 1, ServerMajor: 1, ServerMinor: 0}, want: true, wantFrees: 1},
		{name: "supported later minor", reply: &xcbXKBUseExtensionReply{Supported: 1, ServerMajor: 1, ServerMinor: 1}, want: true, wantFrees: 1},
		{name: "server does not support requested version", reply: &xcbXKBUseExtensionReply{ServerMajor: 1}, wantFrees: 1},
		{name: "wrong major version", reply: &xcbXKBUseExtensionReply{Supported: 1, ServerMajor: 2}, wantFrees: 1},
		{name: "null reply", replyNil: true},
		{name: "protocol error and reply", reply: &xcbXKBUseExtensionReply{}, serverErr: true, wantFrees: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			frees := 0
			var requestedConnection uintptr
			var requestedMajor, requestedMinor uint16
			var errorMarker uint32
			xkb := &xcbXKBAPI{
				useExtension: func(connection uintptr, major, minor uint16) xcbXKBUseExtensionCookie {
					requestedConnection, requestedMajor, requestedMinor = connection, major, minor
					return xcbXKBUseExtensionCookie{Sequence: 7}
				},
				useExtensionReply: func(connection uintptr, cookie xcbXKBUseExtensionCookie, nativeError *unsafe.Pointer) *xcbXKBUseExtensionReply {
					if connection != requestedConnection || cookie.Sequence != 7 {
						t.Fatalf("reply called with connection %#x and cookie %#v", connection, cookie)
					}
					if test.serverErr {
						*nativeError = unsafe.Pointer(&errorMarker)
					}
					if test.replyNil {
						return nil
					}
					return test.reply
				},
			}
			api := &xcbAPI{xkb: xkb, free: func(unsafe.Pointer) { frees++ }}
			got := api.negotiateXKB(0x1234)
			if got != test.want {
				t.Fatalf("negotiateXKB() = %t, want %t", got, test.want)
			}
			if requestedConnection != 0x1234 || requestedMajor != 1 || requestedMinor != 0 {
				t.Fatalf("UseExtension request = connection %#x version %d.%d, want connection 0x1234 version 1.0", requestedConnection, requestedMajor, requestedMinor)
			}
			if frees != test.wantFrees {
				t.Fatalf("freed %d native replies/errors, want %d", frees, test.wantFrees)
			}
		})
	}
}

func TestNegotiateXKBUnavailable(t *testing.T) {
	if (&xcbAPI{}).negotiateXKB(0x1234) {
		t.Fatal("negotiated XKB without an optional XKB library")
	}
}

func TestNegotiateXKBLiveConnection(t *testing.T) {
	api, err := loadXCB()
	if err != nil {
		t.Fatal(err)
	}
	if api.xkb == nil {
		t.Skip("optional libxcb-xkb is unavailable")
	}
	var screen int32
	connection := api.connect(nil, &screen)
	if connection == 0 {
		t.Skip("no X server connection is available")
	}
	defer api.disconnect(connection)
	if api.connectionHasError(connection) != 0 {
		t.Skip("X server connection is unavailable")
	}
	if !api.negotiateXKB(connection) {
		t.Skip("XKB extension is unavailable or refused protocol version 1.0")
	}
}
