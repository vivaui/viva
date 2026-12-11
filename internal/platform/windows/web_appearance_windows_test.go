package windows

import (
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

const hresultFail = 0x80004005

type fakeWebAppearanceState struct {
	queryStatus  uintptr
	getStatus    uintptr
	putStatus    uintptr
	unexpectedID bool
	putCalls     int
	lastScheme   uintptr
	relExtended  int
	relProfile   int
}

var (
	fakeWebAppearanceOnce    sync.Once
	fakeWebAppearanceCurrent *fakeWebAppearanceState
	fakeWebAppearanceViewTbl [3]uintptr
	fakeWebAppearanceExtTbl  [106]uintptr
	fakeWebAppearanceProfTbl [10]uintptr
	fakeWebAppearanceViewPtr = &fakeWebAppearanceViewTbl
	fakeWebAppearanceExtPtr  = &fakeWebAppearanceExtTbl
	fakeWebAppearanceProfPtr = &fakeWebAppearanceProfTbl
)

// setupFakeWebAppearance installs a single reusable set of COM callbacks so repeated
// test runs never exhaust Go's fixed Windows syscall callback table.
func setupFakeWebAppearance(state *fakeWebAppearanceState) uintptr {
	fakeWebAppearanceOnce.Do(func() {
		fakeWebAppearanceViewTbl[0] = syscall.NewCallback(func(this, iid, result uintptr) uintptr {
			s := fakeWebAppearanceCurrent
			if *(*guid)(pointer(iid)) != interfaceWebView13 {
				s.unexpectedID = true
			}
			if s.queryStatus != 0 {
				*(*uintptr)(pointer(result)) = 0
				return s.queryStatus
			}
			*(*uintptr)(pointer(result)) = uintptr(unsafe.Pointer(&fakeWebAppearanceExtPtr))
			return 0
		})
		fakeWebAppearanceExtTbl[2] = syscall.NewCallback(func(this uintptr) uintptr {
			fakeWebAppearanceCurrent.relExtended++
			return 0
		})
		fakeWebAppearanceExtTbl[viewGetProfile] = syscall.NewCallback(func(this, result uintptr) uintptr {
			s := fakeWebAppearanceCurrent
			if s.getStatus != 0 {
				*(*uintptr)(pointer(result)) = 0
				return s.getStatus
			}
			*(*uintptr)(pointer(result)) = uintptr(unsafe.Pointer(&fakeWebAppearanceProfPtr))
			return 0
		})
		fakeWebAppearanceProfTbl[2] = syscall.NewCallback(func(this uintptr) uintptr {
			fakeWebAppearanceCurrent.relProfile++
			return 0
		})
		fakeWebAppearanceProfTbl[profilePutPreferredColorScheme] = syscall.NewCallback(func(this, value uintptr) uintptr {
			s := fakeWebAppearanceCurrent
			s.putCalls++
			s.lastScheme = value
			return s.putStatus
		})
	})
	fakeWebAppearanceCurrent = state
	return uintptr(unsafe.Pointer(&fakeWebAppearanceViewPtr))
}

func TestWebAppearanceUpdatesProfileAndReleasesInterfaces(t *testing.T) {
	cases := []struct {
		name string
		mode int32
		want uintptr
	}{
		{name: "system", mode: 0, want: webColorSchemeAuto},
		{name: "light", mode: 1, want: webColorSchemeLight},
		{name: "dark", mode: 2, want: webColorSchemeDark},
		{name: "unknown falls back to auto", mode: 99, want: webColorSchemeAuto},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeWebAppearanceState{lastScheme: 99}
			view := setupFakeWebAppearance(fake)
			if err := setWebAppearance(view, tc.mode); err != nil {
				t.Fatal(err)
			}
			if fake.unexpectedID {
				t.Fatal("queried an unexpected WebView2 interface")
			}
			if fake.lastScheme != tc.want || fake.putCalls != 1 || fake.relExtended != 1 || fake.relProfile != 1 {
				t.Fatalf("scheme=%d, calls=%d, releases=(%d, %d), want (%d, 1, 1, 1)",
					fake.lastScheme, fake.putCalls, fake.relExtended, fake.relProfile, tc.want)
			}
		})
	}
}

func TestWebAppearanceHandlesMissingProfileInterface(t *testing.T) {
	fake := &fakeWebAppearanceState{queryStatus: hresultNoInterface}
	view := setupFakeWebAppearance(fake)
	if err := setWebAppearance(view, 2); err == nil {
		t.Fatal("missing ICoreWebView2_13 should return an error")
	}
	if fake.relExtended != 0 || fake.relProfile != 0 {
		t.Fatalf("unexpected releases on missing interface: (%d, %d)", fake.relExtended, fake.relProfile)
	}
}

func TestWebAppearanceReleasesInterfacesOnErrors(t *testing.T) {
	t.Run("get_Profile failure releases ICoreWebView2_13", func(t *testing.T) {
		fake := &fakeWebAppearanceState{getStatus: hresultFail}
		view := setupFakeWebAppearance(fake)
		if err := setWebAppearance(view, 2); err == nil {
			t.Fatal("failed get_Profile should return an error")
		}
		if fake.relExtended != 1 || fake.relProfile != 0 {
			t.Fatalf("releases=(%d, %d), want (1, 0)", fake.relExtended, fake.relProfile)
		}
	})
	t.Run("put_PreferredColorScheme failure releases both interfaces", func(t *testing.T) {
		fake := &fakeWebAppearanceState{putStatus: hresultFail}
		view := setupFakeWebAppearance(fake)
		if err := setWebAppearance(view, 2); err == nil {
			t.Fatal("failed put_PreferredColorScheme should return an error")
		}
		if fake.relExtended != 1 || fake.relProfile != 1 {
			t.Fatalf("releases=(%d, %d), want (1, 1)", fake.relExtended, fake.relProfile)
		}
	})
}

func TestWebAppearanceSkipsPendingAndClosedPages(t *testing.T) {
	(&windowsWeb{}).applyAppearance()
	(&windowsWeb{closed: true, view: 1}).applyAppearance()
}

func TestWebAppearanceCachesAppliedModeAndUpdatesViaSettingsChanged(t *testing.T) {
	previous := appearancePin.Swap(2)
	defer appearancePin.Store(previous)

	fake := &fakeWebAppearanceState{putStatus: hresultFail}
	view := setupFakeWebAppearance(fake)
	page := &windowsWeb{view: view}
	state := &windowState{web: &webHost{pages: map[uint32]*windowsWeb{1: page}}}

	// A failed attempt must not be cached so a later settingsChanged can retry.
	state.settingsChanged()
	if page.appearanceApplied || fake.putCalls != 1 {
		t.Fatalf("after failed apply: applied=%v, calls=%d, want (false, 1)", page.appearanceApplied, fake.putCalls)
	}

	fake.putStatus = 0
	state.settingsChanged()
	if !page.appearanceApplied || page.appliedAppearance != 2 || fake.putCalls != 2 || fake.lastScheme != webColorSchemeDark {
		t.Fatalf("after dark apply: applied=%v, mode=%d, calls=%d, scheme=%d",
			page.appearanceApplied, page.appliedAppearance, fake.putCalls, fake.lastScheme)
	}

	// Unrelated WM_SETTINGCHANGE with the same pinned mode must skip COM calls.
	state.settingsChanged()
	if fake.putCalls != 2 {
		t.Fatalf("redundant settingsChanged made %d calls, want 2", fake.putCalls)
	}

	// Switching the pinned mode must update the profile.
	appearancePin.Store(1)
	state.settingsChanged()
	if page.appliedAppearance != 1 || fake.putCalls != 3 || fake.lastScheme != webColorSchemeLight {
		t.Fatalf("after light switch: mode=%d, calls=%d, scheme=%d",
			page.appliedAppearance, fake.putCalls, fake.lastScheme)
	}
}
