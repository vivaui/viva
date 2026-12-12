//go:build linux && !android

package app

import linuxplatform "github.com/vivaui/viva/internal/platform/linux"

const capabilitySchemeSettings Capability = 0

func nativeSchemeHandlerAvailable(scheme string) (bool, error) {
	available, err := linuxplatform.SchemeHandlerAvailable(scheme)
	return available, linuxSystemError(err)
}

func nativeSchemeRoute(scheme string) (SchemeRoute, error) {
	handler, thisApp, err := linuxplatform.DefaultSchemeHandler(scheme)
	if err != nil {
		return SchemeRoute{}, linuxSystemError(err)
	}
	return SchemeRoute{Handler: handler, ThisApp: thisApp, Association: handler}, nil
}

func nativeClaimScheme(scheme string) error {
	return linuxSystemError(linuxplatform.ClaimSchemeHandler(scheme))
}

func nativeReleaseScheme(scheme, previous string) error {
	return linuxSystemError(linuxplatform.ReleaseSchemeHandler(scheme, previous))
}

func nativeOpenSchemeSettings(string) error { return ErrUnsupported }
