//go:build windows

package windows

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const testOtherClient = `D:\Program Files\OtherClient\OtherClient.exe`

func blockedTestSchemeManager(t *testing.T) schemeManager {
	t.Helper()
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	mgr.lookupRoute = func(string, string) (string, bool, error) { return testOtherClient, false, nil }
	return mgr
}

func utf16Value(t *testing.T, valueType uint32, text string) schemeRegValue {
	t.Helper()
	units, err := windows.UTF16FromString(text)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 2*len(units))
	for i, unit := range units {
		data[2*i], data[2*i+1] = byte(unit), byte(unit>>8)
	}
	return schemeRegValue{Present: true, Type: valueType, Data: data}
}

func encodeTestAssociation(t *testing.T, assoc schemeAssociation) string {
	t.Helper()
	encoded, err := encodeSchemeAssociation(assoc)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func testCommandSnapshot(value schemeRegValue) schemeAssociation {
	return schemeAssociation{Version: 1, HKCU: schemeClassSnapshot{BaseExisted: true, CmdExisted: true, CmdDefault: value}}
}

func TestSchemeManagerReleaseRefusesABadSavedAssociation(t *testing.T) {
	notepad := utf16Value(t, registry.SZ, `"C:\Windows\notepad.exe" "%1"`)
	withNUL := append(append([]byte{}, utf16Value(t, registry.SZ, `"C:\a.exe"`).Data[:22]...), notepad.Data...)
	cases := map[string]string{
		"corrupt JSON":       schemeAssociationTag + `{"v":1,"hkcu":`,
		"trailing data":      schemeAssociationTag + `{"v":1}{"v":1}`,
		"unknown field":      schemeAssociationTag + `{"v":1,"extra":true}`,
		"version mismatch":   schemeAssociationTag + `{"v":2,"handler":"C:\\x.exe"}`,
		"missing version":    schemeAssociationTag + `{"handler":"C:\\x.exe"}`,
		"oversized":          schemeAssociationTag + `{"v":1,"handler":"` + strings.Repeat("a", maxSchemeAssociation) + `"}`,
		"binary command":     encodeTestAssociation(t, testCommandSnapshot(schemeRegValue{Present: true, Type: registry.BINARY, Data: notepad.Data})),
		"odd UTF-16 length":  encodeTestAssociation(t, testCommandSnapshot(schemeRegValue{Present: true, Type: registry.SZ, Data: notepad.Data[:len(notepad.Data)-3]})),
		"lone surrogate":     encodeTestAssociation(t, testCommandSnapshot(schemeRegValue{Present: true, Type: registry.SZ, Data: []byte{0x00, 0xd8, 'a', 0}})),
		"embedded NUL":       encodeTestAssociation(t, testCommandSnapshot(schemeRegValue{Present: true, Type: registry.SZ, Data: withNUL})),
		"relative program":   encodeTestAssociation(t, testCommandSnapshot(utf16Value(t, registry.SZ, `..\evil\run.bat "%1"`))),
		"no program":         encodeTestAssociation(t, testCommandSnapshot(utf16Value(t, registry.SZ, `   `))),
		"app chooser":        encodeTestAssociation(t, testCommandSnapshot(utf16Value(t, registry.EXPAND_SZ, `"%SystemRoot%\System32\OpenWith.exe" "%1"`))),
		"multi-string value": encodeTestAssociation(t, schemeAssociation{Version: 1, HKCU: schemeClassSnapshot{BaseExisted: true, BaseDefault: schemeRegValue{Present: true, Type: registry.MULTI_SZ, Data: notepad.Data}}}),
		"oversized value":    encodeTestAssociation(t, schemeAssociation{Version: 1, HKCU: schemeClassSnapshot{BaseExisted: true, BaseDefault: utf16Value(t, registry.SZ, strings.Repeat("a", maxSchemeRegValueBytes))}}),
		"absent with data":   encodeTestAssociation(t, schemeAssociation{Version: 1, HKCU: schemeClassSnapshot{BaseExisted: true, BaseDefault: schemeRegValue{Type: registry.SZ, Data: notepad.Data}}}),
		"ProgID command":     encodeTestAssociation(t, schemeAssociation{Version: 1, Capability: schemeCapabilitySnapshot{Recorded: true, ProgCmdExist: true, ProgCmdDefault: utf16Value(t, registry.SZ, `cmd /c calc`)}}),
		"control in handler": encodeTestAssociation(t, schemeAssociation{Version: 1, Handler: "C:\\a.exe\n"}),
		"legacy relative":    `notepad.exe`,
		"legacy quoted":      `"C:\Windows\notepad.exe" --evil`,
		"legacy control":     "C:\\Windows\\notepad.exe\r\n",
	}
	for name, previous := range cases {
		t.Run(name, func(t *testing.T) {
			mgr := blockedTestSchemeManager(t)
			commandPath := mgr.schemeClassPath("testscheme") + `\shell\open\command`
			if err := mgr.writeSchemeCommand("testscheme", `C:\TestApp\testapp.exe`); err != nil {
				t.Fatal(err)
			}
			before := mgr.snapshotSchemeClass("testscheme")
			err := mgr.release("testscheme", previous)
			if err == nil {
				t.Fatal("release accepted a bad saved association")
			}
			if after := mgr.snapshotSchemeClass("testscheme"); !after.equals(before) {
				t.Fatalf("release wrote the registry before refusing (%v)", err)
			}
			if got := readRegistryRawValue(registry.CURRENT_USER, commandPath, "").asString(); got != `"C:\TestApp\testapp.exe" "%1"` {
				t.Fatalf("open command = %q", got)
			}
		})
	}
}

func TestSchemeManagerReleaseRestoresAValidLegacyPath(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	mgr.lookupRoute = func(_, exe string) (string, bool, error) { return exe, true, nil }
	if err := mgr.claim("testscheme"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.release("testscheme", `C:\OtherClient\OtherClient.exe`); err != nil {
		t.Fatal(err)
	}
	got := readRegistryRawValue(registry.CURRENT_USER, mgr.schemeClassPath("testscheme")+`\shell\open\command`, "")
	if got.asString() != `"C:\OtherClient\OtherClient.exe" "%1"` {
		t.Fatalf("legacy release command = %q", got.asString())
	}
}

func TestSchemeManagerTwoClaimsInARowReleaseToTheFirstSnapshot(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	claimed := false
	mgr.lookupRoute = func(_, exe string) (string, bool, error) {
		if claimed {
			return exe, true, nil
		}
		return testOtherClient, false, nil
	}
	schemePath := mgr.schemeClassPath("testscheme")
	const original = `"D:\Program Files\OtherClient\OtherClient.exe" --open "%1"`
	writeTestString(t, schemePath, "", "URL:testscheme")
	writeTestString(t, schemePath+`\shell\open\command`, "", original)

	_, first, _, err := mgr.defaultAssociation("testscheme")
	if err != nil || first == "" {
		t.Fatalf("defaultAssociation = %q, %v", first, err)
	}
	claimed = true
	for range 2 {
		if err := mgr.claim("testscheme"); err != nil {
			t.Fatal(err)
		}
	}
	// A route that is already ours yields no snapshot to replace the first one.
	if _, again, thisApp, _ := mgr.defaultAssociation("testscheme"); !thisApp || again != "" {
		t.Fatalf("after claims: association %q, thisApp %t", again, thisApp)
	}
	if err := mgr.release("testscheme", first); err != nil {
		t.Fatal(err)
	}
	if got := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\open\command`, "").asString(); got != original {
		t.Fatalf("command after release = %q, want %q", got, original)
	}
}

func TestSchemeManagerReleaseKeepsACommandThatOnlyNamesThisProgram(t *testing.T) {
	for name, command := range map[string]string{
		"other arguments": `"C:\TestApp\testapp.exe" --profile work "%1"`,
		"unquoted":        `C:\TestApp\testapp.exe %1`,
	} {
		t.Run(name, func(t *testing.T) {
			mgr := blockedTestSchemeManager(t)
			schemePath := mgr.schemeClassPath("testscheme")
			writeTestString(t, schemePath, "", "URL:testscheme")
			writeTestString(t, schemePath+`\shell\open\command`, "", command)
			if err := mgr.release("testscheme", ""); err != nil {
				t.Fatal(err)
			}
			if got := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\open\command`, "").asString(); got != command {
				t.Fatalf("release removed a command that is not Viva's: %q", got)
			}
		})
	}
}

func TestSchemeManagerRollbackKeepsValuesAddedAfterTheSnapshot(t *testing.T) {
	mgr := blockedTestSchemeManager(t)
	schemePath := mgr.schemeClassPath("testscheme")
	empty := mgr.snapshotSchemeClass("testscheme")
	if err := mgr.writeSchemeCommand("testscheme", `C:\TestApp\testapp.exe`); err != nil {
		t.Fatal(err)
	}
	// The user edits what Viva wrote before the rollback runs.
	writeTestString(t, schemePath, "", "URL:Edited")
	writeTestString(t, schemePath, "Owner", "user")
	if _, err := mgr.restoreSchemeClass("testscheme", `C:\TestApp\testapp.exe`, empty); err != nil {
		t.Fatal(err)
	}
	if got := readRegistryRawValue(registry.CURRENT_USER, schemePath, "").asString(); got != "URL:Edited" {
		t.Fatalf("edited default value = %q", got)
	}
	if got := readRegistryRawValue(registry.CURRENT_USER, schemePath, "Owner").asString(); got != "user" {
		t.Fatalf("added value = %q", got)
	}
	if readRegistryRawValue(registry.CURRENT_USER, schemePath, "URL Protocol").Present {
		t.Fatal("Viva's own URL Protocol value survived")
	}
	if registryKeyExists(registry.CURRENT_USER, schemePath+`\shell`) {
		t.Fatal("Viva's own shell key survived")
	}
}

func TestSetStringIfAbsentReportsAWriteFailure(t *testing.T) {
	_, root := newTestSchemeManager(t, "com.example.testapp", "Test App")
	writeTestString(t, root, "present", "x")
	key, err := registry.OpenKey(registry.CURRENT_USER, root, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if changed, err := setStringIfAbsent(key, "present", "y"); changed || err != nil {
		t.Fatalf("present value: changed %t, err %v", changed, err)
	}
	if changed, err := setStringIfAbsent(key, "missing", "y"); changed || err == nil {
		t.Fatalf("read-only key: changed %t, err %v; want an error", changed, err)
	}
}
