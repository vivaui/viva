package systemauth

import (
	"context"
	"sync"
)

// Provider implements system user verification for an external host.
type Provider interface {
	// Method reports the verification method available on the system without
	// opening a prompt.
	Method() VerificationMethod
	// Verify presents a fresh system authentication prompt for reason and
	// returns nil only when the user was verified. Implementations should
	// return ErrUnavailable, ErrCanceled, ErrForegroundRequired or ErrFailed
	// when applicable and honor ctx cancellation.
	Verify(ctx context.Context, reason string) error
}

type providerBinding struct {
	provider Provider
}

var externalProvider struct {
	sync.RWMutex
	current *providerBinding
}

// Use installs an external host's authentication provider for future Method
// and Verify calls. Passing nil restores the built-in platform behavior. The
// returned release function is idempotent and cannot remove a newer
// registration.
func Use(provider Provider) func() {
	b := &providerBinding{provider: provider}
	externalProvider.Lock()
	externalProvider.current = b
	externalProvider.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalProvider.Lock()
			if externalProvider.current == b {
				externalProvider.current = nil
			}
			externalProvider.Unlock()
		})
	}
}

func selectedProvider() Provider {
	externalProvider.RLock()
	defer externalProvider.RUnlock()
	if b := externalProvider.current; b != nil {
		return b.provider
	}
	return nil
}
