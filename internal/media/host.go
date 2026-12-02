package media

import (
	"sync"

	"github.com/vivaui/viva/internal/platform"
)

// Factory opens an external host's video engine for source.
type Factory func(Source) (Engine, error)

type factoryBinding struct {
	open Factory
}

var externalFactory struct {
	sync.RWMutex
	current *factoryBinding
}

// UseFactory installs an external host's video engine factory for future Open
// calls and enables shared native textures in the frame builder while a
// non-nil factory is installed. Passing nil restores built-in media behavior.
// The returned release function is idempotent and cannot remove a newer
// registration.
func UseFactory(factory Factory) func() {
	b := &factoryBinding{open: factory}
	externalFactory.Lock()
	externalFactory.current = b
	platform.SetMediaNativeTextures(factory != nil)
	externalFactory.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			externalFactory.Lock()
			if externalFactory.current == b {
				externalFactory.current = nil
				platform.SetMediaNativeTextures(false)
			}
			externalFactory.Unlock()
		})
	}
}

func selectedFactory() Factory {
	externalFactory.RLock()
	defer externalFactory.RUnlock()
	if b := externalFactory.current; b != nil {
		return b.open
	}
	return nil
}

// Open opens a video with an installed external host media factory, or with
// the system's built-in media framework when no external factory is active.
func Open(s Source) (Engine, error) {
	if factory := selectedFactory(); factory != nil {
		engine, err := factory(s)
		if err != nil {
			return nil, err
		}
		if engine == nil {
			return nil, ErrUnsupported
		}
		return engine, nil
	}
	return defaultOpen(s)
}
