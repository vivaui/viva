//go:build darwin && !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

const capabilitySchemeSettings Capability = 0

func nativeSchemeHandlerAvailable(scheme string) (bool, error) {
	return darwinplatform.SchemeHandlerAvailable(scheme)
}

func nativeSchemeRoute(scheme string) (SchemeRoute, error) {
	handler, thisApp, err := darwinplatform.DefaultSchemeHandler(scheme)
	if err != nil {
		return SchemeRoute{}, err
	}
	return SchemeRoute{Handler: handler, ThisApp: thisApp, Association: handler}, nil
}

func nativeClaimScheme(scheme string) error { return darwinplatform.ClaimSchemeHandler(scheme) }

func nativeReleaseScheme(scheme, previous string) error {
	return darwinplatform.ReleaseSchemeHandler(scheme, previous)
}

func nativeOpenSchemeSettings(string) error { return ErrUnsupported }
