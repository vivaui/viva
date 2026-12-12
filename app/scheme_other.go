//go:build !darwin && !windows && !linux && !(js && wasm)

package app

const capabilitySchemeSettings Capability = 0

func nativeSchemeHandlerAvailable(string) (bool, error) { return false, ErrUnsupported }

func driverSchemeHandler(string) (available, handled bool) { return false, false }

func nativeSchemeRoute(string) (SchemeRoute, error) { return SchemeRoute{}, ErrUnsupported }

func nativeClaimScheme(string) error { return ErrUnsupported }

func nativeReleaseScheme(string, string) error { return ErrUnsupported }

func nativeOpenSchemeSettings(string) error { return ErrUnsupported }

func driverSchemeRoute(string) (SchemeRoute, bool) { return SchemeRoute{}, false }

func driverClaimScheme(string) (error, bool) { return nil, false }

func driverReleaseScheme(string, string) (error, bool) { return nil, false }

func driverOpenSchemeSettings(string) (error, bool) { return nil, false }
