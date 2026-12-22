//go:build darwin && !capi_cgo

package capi

import "github.com/ebitengine/purego"

func init() {
	// Borrowed scopes compare identities only while their owner is live.
	// Darwin's pthread_self uniquely identifies that live thread. Resolve
	// once; on lookup failure keep app.ThreadID for *all* comparisons.
	self, err := purego.Dlsym(purego.RTLD_DEFAULT, "pthread_self")
	if err != nil || self == 0 {
		return
	}
	appThreadID = func() int64 {
		id, _, _ := purego.SyscallN(self)
		return int64(id)
	}
}
