//go:build darwin && !ios

package darwin

import (
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestFontFamilyInfosMatchFamiliesAndClassifyTraits(t *testing.T) {
	families := FontFamilies()
	infos := FontFamilyInfos()
	if len(families) == 0 {
		t.Fatal("FontFamilies() returned no families")
	}
	if len(infos) != len(families) {
		t.Fatalf("len(FontFamilyInfos()) = %d, want %d matching FontFamilies()", len(infos), len(families))
	}

	byName := make(map[string]platform.FontFamilyInfo, len(infos))
	names := make([]string, len(infos))
	for i, info := range infos {
		if info.Name == "" {
			t.Fatalf("entry %d has empty name", i)
		}
		if _, dup := byName[info.Name]; dup {
			t.Fatalf("duplicate family %q in FontFamilyInfos()", info.Name)
		}
		if info.Name != families[i] {
			t.Fatalf("infos[%d].Name = %q, want %q matching FontFamilies()", i, info.Name, families[i])
		}
		byName[info.Name] = info
		names[i] = info.Name
	}
	if !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
		t.Fatalf("FontFamilyInfos() is not sorted: %v", names)
	}

	for _, name := range []string{"Menlo", "Courier"} {
		if info, ok := byName[name]; ok && !info.IsMonospace {
			t.Errorf("%q should have IsMonospace == true, got %+v", name, info)
		}
	}
	// Note: Apple Symbols is intentionally not asserted here because macOS
	// reports no symbolic class (0x0), OS/2 sFamilyClass 0x0000, PANOSE family 2
	// (Latin Text), and real glyphs for 'A', 'a', and '0' in AppleSymbols.ttf.
	for _, name := range []string{"Zapf Dingbats", "Symbol", "Wingdings", "Webdings"} {
		if info, ok := byName[name]; ok && !info.IsSymbol {
			t.Errorf("%q should have IsSymbol == true, got %+v", name, info)
		}
	}
	for _, name := range []string{"Helvetica", "Arial"} {
		if info, ok := byName[name]; ok && info.IsSymbol {
			t.Errorf("%q should have IsSymbol == false, got %+v", name, info)
		}
	}

	foundCJK := false
	for _, info := range infos {
		if info.Name == "PingFang SC" || strings.HasPrefix(info.Name, "Hiragino") {
			if !info.SupportsCJK {
				t.Errorf("%q should have SupportsCJK == true, got %+v", info.Name, info)
			}
			foundCJK = true
		}
	}
	if !foundCJK {
		t.Log("neither PingFang SC nor Hiragino installed on this host")
	}
}
