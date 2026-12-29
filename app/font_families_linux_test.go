//go:build linux && !android

package app

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// Fontconfig removes a process font from enumeration when its last holder
// releases it. Exercise that path without going through app.RegisterFont.
func TestFontFamiliesFollowPlatformRegistrar(t *testing.T) {
	registrar, ok := PlatformTextEngine().(gfx.FontRegistrar)
	if !ok {
		t.Skip("no platform font registrar")
	}
	const name = "Viva Test Grid"
	RefreshFontFamilies()
	t.Cleanup(RefreshFontFamilies)
	if listsFamily(name) {
		t.Skip("test font already installed")
	}
	check := func(want bool) {
		t.Helper()
		listed := listsFamily(name)
		mono := slices.Contains(MonospaceFamilies(), name)
		info := slices.ContainsFunc(FontFamilyInfos(), func(info FontFamilyInfo) bool {
			return info.Name == name && info.IsMonospace
		})
		if listed != want || mono != want || info != want {
			t.Fatalf("%q: listed=%v mono=%v info=%v, want all %v", name, listed, mono, info, want)
		}
	}
	check(false)
	_, unregister, err := registrar.RegisterFont(gridFont)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unregister)
	check(true)
	unregister()
	check(false)
}

// A result obtained before registration must not be published as a snapshot
// of the new generation, even if enumeration finishes after registration.
func TestFontFamiliesDiscardScanOverlappingRegistration(t *testing.T) {
	registrar, ok := PlatformTextEngine().(gfx.FontRegistrar)
	if !ok {
		t.Skip("no platform font registrar")
	}
	withFakeFontReaders(t, nil, nil, nil)
	scanned, resume := make(chan struct{}), make(chan struct{})
	first := true
	readFontFamilies = func() []string {
		if first {
			first = false
			close(scanned)
			<-resume
			return nil
		}
		return []string{"Viva Test Grid"}
	}
	done := make(chan struct{})
	go func() {
		FontFamilies()
		close(done)
	}()
	<-scanned
	name, unregister, err := registrar.RegisterFont(gridFont)
	close(resume)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	if !listsFamily(name) {
		t.Fatal("reused a scan from before registration")
	}
}
