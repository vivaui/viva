package app

import (
	"errors"
	"slices"
	"testing"
)

func withFakeFontReaders(t *testing.T, families []string, mono []string, infos []FontFamilyInfo) (famCalls, monoCalls, infoCalls *int) {
	t.Helper()
	var fc, mc, ic int
	prevFam, prevMono, prevInfo := readFontFamilies, readMonospaceFamilies, readFontFamilyInfos
	readFontFamilies = func() []string {
		fc++
		return slices.Clone(families)
	}
	readMonospaceFamilies = func() []string {
		mc++
		return slices.Clone(mono)
	}
	readFontFamilyInfos = func() []FontFamilyInfo {
		ic++
		return slices.Clone(infos)
	}
	RefreshFontFamilies()
	t.Cleanup(func() {
		readFontFamilies = prevFam
		readMonospaceFamilies = prevMono
		readFontFamilyInfos = prevInfo
		RefreshFontFamilies()
	})
	return &fc, &mc, &ic
}

func TestFontFamilyGettersCacheAndReturnDefensiveCopies(t *testing.T) {
	famCalls, monoCalls, infoCalls := withFakeFontReaders(t,
		[]string{"Arial", "Menlo"},
		[]string{"Menlo"},
		[]FontFamilyInfo{
			{Name: "Arial"},
			{Name: "Menlo", IsMonospace: true},
		},
	)

	firstFam := FontFamilies()
	secondFam := FontFamilies()
	if *famCalls != 1 {
		t.Fatalf("FontFamilies() enumerated %d times, want 1", *famCalls)
	}
	firstFam[0] = "MUTATED"
	if got := FontFamilies(); !slices.Equal(got, secondFam) || got[0] != "Arial" {
		t.Fatalf("mutating returned FontFamilies() slice leaked into cache: %v", got)
	}

	firstMono := MonospaceFamilies()
	secondMono := MonospaceFamilies()
	if *monoCalls != 1 {
		t.Fatalf("MonospaceFamilies() enumerated %d times, want 1", *monoCalls)
	}
	firstMono[0] = "MUTATED"
	if got := MonospaceFamilies(); !slices.Equal(got, secondMono) || got[0] != "Menlo" {
		t.Fatalf("mutating returned MonospaceFamilies() slice leaked into cache: %v", got)
	}

	firstInfo := FontFamilyInfos()
	secondInfo := FontFamilyInfos()
	if *infoCalls != 1 {
		t.Fatalf("FontFamilyInfos() enumerated %d times, want 1", *infoCalls)
	}
	firstInfo[0].Name = "MUTATED"
	firstInfo[0].IsSymbol = true
	if got := FontFamilyInfos(); !slices.Equal(got, secondInfo) || got[0].Name != "Arial" || got[0].IsSymbol {
		t.Fatalf("mutating returned FontFamilyInfos() slice leaked into cache: %v", got)
	}
	if *famCalls != 1 || *monoCalls != 1 || *infoCalls != 1 {
		t.Fatalf("unexpected re-enumeration counts: fam=%d mono=%d info=%d", *famCalls, *monoCalls, *infoCalls)
	}
}

func TestRefreshFontFamiliesInvalidatesAllCaches(t *testing.T) {
	famCalls, monoCalls, infoCalls := withFakeFontReaders(t,
		[]string{"Helvetica"},
		[]string{"Menlo"},
		[]FontFamilyInfo{{Name: "Helvetica"}},
	)

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 1 || *monoCalls != 1 || *infoCalls != 1 {
		t.Fatalf("initial counts = (%d, %d, %d), want (1, 1, 1)", *famCalls, *monoCalls, *infoCalls)
	}

	RefreshFontFamilies()

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 2 || *monoCalls != 2 || *infoCalls != 2 {
		t.Fatalf("after RefreshFontFamilies counts = (%d, %d, %d), want (2, 2, 2)", *famCalls, *monoCalls, *infoCalls)
	}
}

func TestRegisterFontAndUnregisterInvalidateCache(t *testing.T) {
	famCalls, monoCalls, infoCalls := withFakeFontReaders(t,
		[]string{"Helvetica"},
		[]string{"Menlo"},
		[]FontFamilyInfo{{Name: "Helvetica"}},
	)

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()

	_, unregister, err := RegisterFont(gridFont)
	if errors.Is(err, ErrUnsupported) {
		t.Skip("this platform takes no fonts at run time:", err)
	}
	if err != nil {
		t.Fatal(err)
	}

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 2 || *monoCalls != 2 || *infoCalls != 2 {
		t.Fatalf("after RegisterFont counts = (%d, %d, %d), want (2, 2, 2)", *famCalls, *monoCalls, *infoCalls)
	}

	unregister()
	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 3 || *monoCalls != 3 || *infoCalls != 3 {
		t.Fatalf("after unregister counts = (%d, %d, %d), want (3, 3, 3)", *famCalls, *monoCalls, *infoCalls)
	}

	// Second unregister call is idempotent and does not invalidate again.
	unregister()
	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 3 || *monoCalls != 3 || *infoCalls != 3 {
		t.Fatalf("after duplicate unregister counts = (%d, %d, %d), want (3, 3, 3)", *famCalls, *monoCalls, *infoCalls)
	}
}

func TestRegisterFontFailureDoesNotInvalidateCache(t *testing.T) {
	famCalls, monoCalls, infoCalls := withFakeFontReaders(t,
		[]string{"Helvetica"},
		[]string{"Menlo"},
		[]FontFamilyInfo{{Name: "Helvetica"}},
	)

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()

	if _, _, err := RegisterFont([]byte("not a font")); err == nil {
		t.Fatal("garbage was registered")
	}

	_ = FontFamilies()
	_ = MonospaceFamilies()
	_ = FontFamilyInfos()
	if *famCalls != 1 || *monoCalls != 1 || *infoCalls != 1 {
		t.Fatalf("failed RegisterFont invalidated cache: counts = (%d, %d, %d), want (1, 1, 1)", *famCalls, *monoCalls, *infoCalls)
	}
}
