package windows

import (
	"unsafe"

	"github.com/vivaui/viva/internal/diag"
)

// ICoreWebView2_13 adds get_Profile at slot 105; ICoreWebView2Profile exposes
// put_PreferredColorScheme at slot 9 (WebView2 SDK 1.0.1210.39, Runtime 101 and newer).
const (
	viewGetProfile                 = 105
	profilePutPreferredColorScheme = 9

	// COREWEBVIEW2_PREFERRED_COLOR_SCHEME values, matching appearancePin.
	webColorSchemeAuto  = 0
	webColorSchemeLight = 1
	webColorSchemeDark  = 2
)

var interfaceWebView13 = guid{0xf75f09a8, 0x667e, 0x4983, [8]byte{0x88, 0xd6, 0xc8, 0x77, 0x3f, 0x31, 0x5e, 0x84}}

func webColorScheme(mode int32) uintptr {
	switch mode {
	case 1:
		return webColorSchemeLight
	case 2:
		return webColorSchemeDark
	default:
		return webColorSchemeAuto
	}
}

// applyAppearance runs on the window thread. PreferredColorScheme applies to the
// WebView2 profile (and therefore every page sharing that profile) and updates
// prefers-color-scheme in already loaded documents without reloading them.
func (page *windowsWeb) applyAppearance() {
	if page.closed || page.view == 0 {
		return
	}
	mode := appearancePin.Load()
	if page.appearanceApplied && page.appliedAppearance == mode {
		return
	}
	if err := setWebAppearance(page.view, mode); err != nil {
		if diag.Enabled(diag.Warn) {
			diag.Report(diag.Warn, "web", "appearance", err.Error())
		}
		return
	}
	page.appearanceApplied, page.appliedAppearance = true, mode
}

func setWebAppearance(view uintptr, mode int32) error {
	var extended uintptr
	if err := hresult(comCall2(view, 0, uintptr(unsafe.Pointer(&interfaceWebView13)), uintptr(unsafe.Pointer(&extended)))); err != nil {
		return err
	}
	if extended == 0 {
		return nil
	}
	defer release(&extended)
	var profile uintptr
	if err := hresult(comCall1(extended, viewGetProfile, uintptr(unsafe.Pointer(&profile)))); err != nil {
		return err
	}
	if profile == 0 {
		return nil
	}
	defer release(&profile)
	return hresult(comCall1(profile, profilePutPreferredColorScheme, webColorScheme(mode)))
}
