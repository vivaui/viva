//go:build windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

const capabilitySchemeSettings = CapabilitySchemeSettings

func nativeSchemeHandlerAvailable(scheme string) (bool, error) {
	return windowsplatform.SchemeHandlerAvailable(scheme)
}

func nativeSchemeRoute(scheme string) (SchemeRoute, error) {
	handler, association, thisApp, err := windowsplatform.DefaultSchemeAssociation(scheme)
	if err != nil {
		return SchemeRoute{}, err
	}
	return SchemeRoute{Handler: handler, ThisApp: thisApp, Association: association}, nil
}

func nativeClaimScheme(scheme string) error { return windowsplatform.ClaimSchemeHandler(scheme) }

func nativeReleaseScheme(scheme, previous string) error {
	return windowsplatform.ReleaseSchemeHandler(scheme, previous)
}

func nativeOpenSchemeSettings(scheme string) error {
	return windowsplatform.OpenSchemeSettings(scheme)
}
