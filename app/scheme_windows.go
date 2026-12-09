//go:build windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func nativeSchemeHandlerAvailable(scheme string) (bool, error) {
	return windowsplatform.SchemeHandlerAvailable(scheme)
}

func nativeSchemeRoute(scheme string) (SchemeRoute, error) {
	handler, thisApp, err := windowsplatform.DefaultSchemeHandler(scheme)
	if err != nil {
		return SchemeRoute{}, err
	}
	return SchemeRoute{Handler: handler, ThisApp: thisApp}, nil
}

func nativeClaimScheme(scheme string) error { return windowsplatform.ClaimSchemeHandler(scheme) }

func nativeReleaseScheme(scheme, previous string) error {
	return windowsplatform.ReleaseSchemeHandler(scheme, previous)
}
