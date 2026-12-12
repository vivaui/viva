//go:build js && wasm

package app

const capabilitySchemeSettings Capability = 0

func nativeSchemeHandlerAvailable(string) (bool, error) { return false, ErrUnsupported }

func nativeSchemeRoute(string) (SchemeRoute, error) { return SchemeRoute{}, ErrUnsupported }

func nativeClaimScheme(string) error { return ErrUnsupported }

func nativeReleaseScheme(string, string) error { return ErrUnsupported }

func nativeOpenSchemeSettings(string) error { return ErrUnsupported }
