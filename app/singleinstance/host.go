//go:build darwin || windows || linux || (viva_host && !js)

package singleinstance

import "sync"

// Claimer implements single-instance coordination for an external host. It
// either claims id as the primary running copy (returning primary true and an
// optional close callback) or hands args to the running copy (returning
// primary false). When primary is true, onLaunch is called whenever a later
// launch delivers arguments to this instance.
type Claimer func(id string, args []string, onLaunch func(args []string)) (close func(), primary bool, err error)

type claimerBinding struct {
	claim Claimer
}

var externalClaimer struct {
	sync.RWMutex
	current *claimerBinding
}

// UseClaimer installs an external host's single-instance claimer for future
// SingleInstance calls. Passing nil restores the built-in socket or named-pipe
// claimer. The returned release function is idempotent and cannot remove a
// newer registration.
func UseClaimer(claimer Claimer) func() {
	b := &claimerBinding{claim: claimer}
	externalClaimer.Lock()
	externalClaimer.current = b
	externalClaimer.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalClaimer.Lock()
			if externalClaimer.current == b {
				externalClaimer.current = nil
			}
			externalClaimer.Unlock()
		})
	}
}

func selectedClaimer() Claimer {
	externalClaimer.RLock()
	defer externalClaimer.RUnlock()
	if b := externalClaimer.current; b != nil {
		return b.claim
	}
	return nil
}
