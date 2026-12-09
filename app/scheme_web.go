//go:build js && wasm

package app

func nativeSchemeHandlerAvailable(string) (bool, error) { return false, ErrUnsupported }

func nativeSchemeRoute(string) (SchemeRoute, error) { return SchemeRoute{}, ErrUnsupported }

func nativeClaimScheme(string) error { return ErrUnsupported }

func nativeReleaseScheme(string, string) error { return ErrUnsupported }
