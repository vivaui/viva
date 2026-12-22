//go:build windows

package windows

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func deleteTestKeyTree(root registry.Key, path string) error {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.READ)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	names, err := key.ReadSubKeyNames(-1)
	key.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := deleteTestKeyTree(root, path+`\`+name); err != nil {
			return err
		}
	}
	return registry.DeleteKey(root, path)
}

func newTestSchemeManager(t *testing.T, appID, appName string) (schemeManager, string) {
	t.Helper()
	root := fmt.Sprintf(`Software\VivaSchemeTest-%d`, time.Now().UnixNano())
	t.Cleanup(func() {
		_ = deleteTestKeyTree(registry.CURRENT_USER, root)
	})
	return schemeManager{
		softwarePrefix: root + `\Software`,
		classesPrefix:  root + `\Classes`,
		urlAssocPrefix: root + `\UrlAssociations`,
		appID:          func() (string, error) { return appID, nil },
		appName:        func(string) string { return appName },
		executable:     func() (string, error) { return `C:\TestApp\testapp.exe`, nil },
	}, root
}

func writeTestString(t *testing.T, path, name, value string) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatalf("CreateKey %s: %v", path, err)
	}
	defer key.Close()
	if err := key.SetStringValue(name, value); err != nil {
		t.Fatalf("SetStringValue %s\\%s: %v", path, name, err)
	}
}

func writeTestExpandString(t *testing.T, path, name, value string) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatalf("CreateKey %s: %v", path, err)
	}
	defer key.Close()
	if err := key.SetExpandStringValue(name, value); err != nil {
		t.Fatalf("SetExpandStringValue %s\\%s: %v", path, name, err)
	}
}

func writeTestDWord(t *testing.T, path, name string, value uint32) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatalf("CreateKey %s: %v", path, err)
	}
	defer key.Close()
	if err := key.SetDWordValue(name, value); err != nil {
		t.Fatalf("SetDWordValue %s\\%s: %v", path, name, err)
	}
}

func TestSchemeManagerDirectClaimAndReleasePreservesArgsTypesAndSiblingVerbs(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	var notified int
	mgr.notify = func() { notified++ }

	schemePath := mgr.schemeClassPath("testscheme")
	const origBase = `%SystemRoot%\testscheme-desc`
	const origCmd = `"%LOCALAPPDATA%\OtherClient\client.exe" --jump --token "%1"`
	writeTestExpandString(t, schemePath, "", origBase)
	writeTestDWord(t, schemePath, "CustomFlag", 42)
	writeTestExpandString(t, schemePath+`\shell\open\command`, "", origCmd)
	writeTestString(t, schemePath+`\shell\inspect\command`, "", `"C:\Other\inspect.exe" "%1"`)

	claiming := false
	mgr.lookupRoute = func(scheme, exe string) (string, bool, error) {
		if claiming {
			return exe, true, nil
		}
		return `C:\OtherClient\client.exe`, false, nil
	}

	handler, assoc, thisApp, err := mgr.defaultAssociation("testscheme")
	if err != nil {
		t.Fatal(err)
	}
	if thisApp || handler != `C:\OtherClient\client.exe` || !strings.HasPrefix(assoc, schemeAssociationTag) {
		t.Fatalf("defaultAssociation = (%q, %q, %t), want client.exe + snapshot", handler, assoc, thisApp)
	}

	claiming = true
	if err := mgr.claim("testscheme"); err != nil {
		t.Fatalf("claim failed: %v", err)
	}
	if notified != 0 {
		t.Fatalf("direct claim registered capabilities unnecessarily (%d notifies)", notified)
	}

	// Verify claim wrote our executable, then release back to saved association.
	if got := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\open\command`, ""); got.asString() != `"C:\TestApp\testapp.exe" "%1"` {
		t.Fatalf("claimed command = %q", got.asString())
	}
	if err := mgr.release("testscheme", assoc); err != nil {
		t.Fatalf("release failed: %v", err)
	}

	gotCmd := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\open\command`, "")
	if !gotCmd.Present || gotCmd.Type != registry.EXPAND_SZ || gotCmd.asString() != origCmd {
		t.Fatalf("restored command = present:%t type:%d val:%q; want EXPAND_SZ %q",
			gotCmd.Present, gotCmd.Type, gotCmd.asString(), origCmd)
	}
	gotBase := readRegistryRawValue(registry.CURRENT_USER, schemePath, "")
	if !gotBase.Present || gotBase.Type != registry.EXPAND_SZ || gotBase.asString() != origBase {
		t.Fatalf("restored base = present:%t type:%d val:%q; want EXPAND_SZ %q",
			gotBase.Present, gotBase.Type, gotBase.asString(), origBase)
	}
	if readRegistryRawValue(registry.CURRENT_USER, schemePath, "URL Protocol").Present {
		t.Fatal("release left added URL Protocol value behind")
	}
	sibling := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\inspect\command`, "")
	if !sibling.Present || sibling.asString() != `"C:\Other\inspect.exe" "%1"` {
		t.Fatalf("sibling verb damaged: %+v", sibling)
	}
	flagKey, err := registry.OpenKey(registry.CURRENT_USER, schemePath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	flagVal, _, err := flagKey.GetIntegerValue("CustomFlag")
	flagKey.Close()
	if err != nil || flagVal != 42 {
		t.Fatalf("CustomFlag = %d, %v; want 42", flagVal, err)
	}
}

func TestSchemeManagerBlockedClaimPreservesPreExistingShellVerbsAndValueTypes(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	var notified int
	mgr.notify = func() { notified++ }
	mgr.lookupRoute = func(string, string) (string, bool, error) {
		return `D:\Program Files\OtherClient\OtherClient.exe`, false, nil
	}

	// Pre-existing FileAssociations and pre-existing custom shell verb without shell\open\command.
	writeTestString(t, mgr.capabilitiesPath("com.example.testapp")+`\FileAssociations`, ".md", "com.example.testapp.md")
	schemePath := mgr.schemeClassPath("testscheme")
	const origDesc = `%SystemRoot%\OtherClientScheme`
	writeTestExpandString(t, schemePath, "", origDesc)
	writeTestString(t, schemePath+`\shell\print\command`, "", `"C:\Printer\print.exe" "%1"`)

	if err := mgr.claim("testscheme"); err != nil {
		t.Fatalf("claim failed: %v", err)
	}
	if notified != 1 {
		t.Fatalf("notify count = %d, want 1", notified)
	}

	// Only shell\open and shell\open\command should be rolled back; shell and shell\print remain intact.
	if registryKeyExists(registry.CURRENT_USER, schemePath+`\shell\open\command`) ||
		registryKeyExists(registry.CURRENT_USER, schemePath+`\shell\open`) {
		t.Fatal("blocked claim left newly created shell\\open keys behind")
	}
	sibling := readRegistryRawValue(registry.CURRENT_USER, schemePath+`\shell\print\command`, "")
	if !sibling.Present || sibling.asString() != `"C:\Printer\print.exe" "%1"` {
		t.Fatalf("blocked claim deleted pre-existing shell\\print verb: %+v", sibling)
	}
	gotBase := readRegistryRawValue(registry.CURRENT_USER, schemePath, "")
	if !gotBase.Present || gotBase.Type != registry.EXPAND_SZ || gotBase.asString() != origDesc {
		t.Fatalf("base value/type changed on rollback: present=%t type=%d val=%q", gotBase.Present, gotBase.Type, gotBase.asString())
	}
	if readRegistryRawValue(registry.CURRENT_USER, schemePath, "URL Protocol").Present {
		t.Fatal("rollback left added URL Protocol value behind")
	}

	// Verify Capabilities\URLAssociations + ProgID + preserved FileAssociations.
	if got := readRegistryRawValue(registry.CURRENT_USER, mgr.capabilitiesPath("com.example.testapp")+`\URLAssociations`, "testscheme"); got.asString() != "com.example.testapp.testscheme" {
		t.Fatalf("URLAssociations\\testscheme = %q", got.asString())
	}
	if got := readRegistryRawValue(registry.CURRENT_USER, mgr.capabilitiesPath("com.example.testapp")+`\FileAssociations`, ".md"); got.asString() != "com.example.testapp.md" {
		t.Fatalf("FileAssociations clobbered: %q", got.asString())
	}
}

func TestSchemeManagerBlockedNoPriorHKCURemovesAddedKeysAndOpenWithIsIgnored(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp.dev", "Test App Dev")
	var notified int
	mgr.notify = func() { notified++ }

	routeExe := `D:\Program Files\OtherClient\OtherClient.exe`
	routeThisApp := false
	mgr.lookupRoute = func(string, string) (string, bool, error) {
		if !routeThisApp && isOpenWithExecutable(routeExe) {
			return "", false, nil
		}
		return routeExe, routeThisApp, nil
	}

	// Capture association before first blocked claim (no HKCU key existed).
	handler, assoc, thisApp, err := mgr.defaultAssociation("testscheme")
	if err != nil || thisApp || handler != routeExe || !strings.HasPrefix(assoc, schemeAssociationTag) {
		t.Fatalf("initial defaultAssociation = (%q, %q, %t, %v)", handler, assoc, thisApp, err)
	}
	if err := mgr.claim("testscheme"); err != nil {
		t.Fatalf("blocked claim failed: %v", err)
	}
	if registryKeyExists(registry.CURRENT_USER, mgr.schemeClassPath("testscheme")) {
		t.Fatal("blocked claim left empty HKCU\\Classes\\testscheme behind")
	}

	// Simulate Windows flipping AssocQueryStringW to OpenWith.exe after Capabilities added.
	routeExe = `C:\WINDOWS\system32\OpenWith.exe`
	h2, assoc2, _, err := mgr.defaultAssociation("testscheme")
	if err != nil || h2 != "" || assoc2 != "" {
		t.Fatalf("OpenWith.exe leaked into defaultAssociation: handler=%q assoc=%q err=%v", h2, assoc2, err)
	}

	// Simulate manual takeover in Windows Settings (UserChoice = com.example.testapp.dev.testscheme).
	writeTestString(t, mgr.urlAssocPrefix+`\testscheme\UserChoice`, "ProgId", "com.example.testapp.dev.testscheme")
	routeExe = `C:\TestApp\testapp.exe`
	routeThisApp = true

	// Release after manual takeover must preserve ProgID and must NOT reconstruct
	// an argumentless HKCU\Classes\testscheme command from an executable path.
	if err := mgr.release("testscheme", assoc); err != nil {
		t.Fatalf("release failed: %v", err)
	}
	if !registryKeyExists(registry.CURRENT_USER, mgr.progIDClassPath("com.example.testapp.dev", "testscheme")) {
		t.Fatal("release deleted ProgID while UserChoice still referenced it")
	}
	if registryKeyExists(registry.CURRENT_USER, mgr.schemeClassPath("testscheme")) {
		t.Fatal("release fabricated HKCU\\Classes\\testscheme command even though prior state had none")
	}

	// Now simulate user switching back in System Settings (UserChoice -> OtherClient.TestScheme),
	// then cleaning up our capability and empty dev app keys.
	writeTestString(t, mgr.urlAssocPrefix+`\testscheme\UserChoice`, "ProgId", "OtherClient.TestScheme")
	routeExe = `D:\Program Files\OtherClient\OtherClient.exe`
	routeThisApp = false
	if err := mgr.release("testscheme", assoc); err != nil {
		t.Fatalf("second release failed: %v", err)
	}
	if registryKeyExists(registry.CURRENT_USER, mgr.progIDClassPath("com.example.testapp.dev", "testscheme")) {
		t.Fatal("unused dev ProgID not cleaned up")
	}
	if registryKeyExists(registry.CURRENT_USER, mgr.softwarePrefix+`\com.example.testapp.dev`) {
		t.Fatal("empty dev Capabilities key left behind")
	}
}

func TestSchemeManagerOpenSettingsRegistersCapabilityAndOpensDefaultAppsURL(t *testing.T) {
	mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
	var opened string
	mgr.openURL = func(target string) error {
		opened = target
		return nil
	}
	if err := mgr.openSettings("testscheme"); err != nil {
		t.Fatalf("openSettings failed: %v", err)
	}
	if opened != "ms-settings:defaultapps?registeredAppUser=com.example.testapp" {
		t.Fatalf("opened = %q", opened)
	}
	if got := readRegistryRawValue(registry.CURRENT_USER, mgr.capabilitiesPath("com.example.testapp")+`\URLAssociations`, "testscheme"); got.asString() != "com.example.testapp.testscheme" {
		t.Fatalf("openSettings did not ensure URLAssociations\\testscheme: %+v", got)
	}
}

func TestReadWriteRawRegistryEmptyStringPreservesType(t *testing.T) {
	_, root := newTestSchemeManager(t, "com.example.testapp", "Test App")
	path := root + `\Classes\rawtest`
	writeTestExpandString(t, path, "", `%TEMP%\test.exe "%1"`)
	writeTestString(t, path, "URL Protocol", "")

	snap := readRegistryRawValue(registry.CURRENT_USER, path, "")
	proto := readRegistryRawValue(registry.CURRENT_USER, path, "URL Protocol")
	if !snap.Present || snap.Type != windows.REG_EXPAND_SZ {
		t.Fatalf("snap = %+v", snap)
	}
	if !proto.Present || proto.Type != windows.REG_SZ {
		t.Fatalf("proto = %+v", proto)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	_ = key.DeleteValue("")
	_ = key.DeleteValue("URL Protocol")
	_ = writeRegistryRawValue(key, "", snap)
	_ = writeRegistryRawValue(key, "URL Protocol", proto)
	key.Close()

	after := readRegistryRawValue(registry.CURRENT_USER, path, "")
	if !after.equals(snap) || after.Type != registry.EXPAND_SZ {
		t.Fatalf("round-trip EXPAND_SZ mismatch: got %+v, want %+v", after, snap)
	}
	if gotProto := readRegistryRawValue(registry.CURRENT_USER, path, "URL Protocol"); !gotProto.equals(proto) {
		t.Fatalf("round-trip empty SZ mismatch: got %+v, want %+v", gotProto, proto)
	}
}

func TestSchemeManagerPreservesPreExistingProgIDAndCapabilityOnRelease(t *testing.T) {
	t.Run("full pre-existing ProgID and capability with snapshot", func(t *testing.T) {
		mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
		mgr.lookupRoute = func(string, string) (string, bool, error) {
			return `D:\Program Files\OtherClient\OtherClient.exe`, false, nil
		}
		mgr.openURL = func(string) error { return nil }

		progPath := mgr.progIDClassPath("com.example.testapp", "testscheme")
		writeTestExpandString(t, progPath, "", `%APPNAME% Custom Scheme`)
		writeTestString(t, progPath, "URL Protocol", "")
		writeTestString(t, progPath, "FriendlyTypeName", "Installer Test App Scheme")
		writeTestExpandString(t, progPath+`\DefaultIcon`, "", `%ProgramFiles%\Custom\testapp.ico,2`)
		writeTestExpandString(t, progPath+`\shell\open\command`, "", `"%ProgramFiles%\TestApp\testapp.exe" --from-installer "%1"`)
		writeTestString(t, progPath+`\shell\print\command`, "", `"C:\TestApp\testapp.exe" --print "%1"`)

		capPath := mgr.capabilitiesPath("com.example.testapp")
		writeTestString(t, capPath, "ApplicationName", "Custom Test App")
		writeTestString(t, capPath+`\FileAssociations`, ".md", "com.example.testapp.md")
		writeTestString(t, capPath+`\URLAssociations`, "testscheme", "Custom.Scheme.ProgID")
		writeTestString(t, mgr.registeredApplicationsPath(), "com.example.testapp", `Software\Custom\Capabilities`)

		_, assoc, thisApp, err := mgr.defaultAssociation("testscheme")
		if err != nil || thisApp || assoc == "" {
			t.Fatalf("defaultAssociation = (%q, %v, %v)", assoc, thisApp, err)
		}
		if err := mgr.claim("testscheme"); err != nil {
			t.Fatalf("claim failed: %v", err)
		}
		if err := mgr.openSettings("testscheme"); err != nil {
			t.Fatalf("openSettings failed: %v", err)
		}
		if err := mgr.release("testscheme", assoc); err != nil {
			t.Fatalf("release failed: %v", err)
		}

		if got := readRegistryRawValue(registry.CURRENT_USER, progPath, ""); got.Type != registry.EXPAND_SZ || got.asString() != `%APPNAME% Custom Scheme` {
			t.Fatalf("ProgID default corrupted: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath, "FriendlyTypeName"); got.asString() != "Installer Test App Scheme" {
			t.Fatalf("FriendlyTypeName lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\DefaultIcon`, ""); got.Type != registry.EXPAND_SZ || got.asString() != `%ProgramFiles%\Custom\testapp.ico,2` {
			t.Fatalf("DefaultIcon corrupted: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\shell\open\command`, ""); got.Type != registry.EXPAND_SZ || got.asString() != `"%ProgramFiles%\TestApp\testapp.exe" --from-installer "%1"` {
			t.Fatalf("ProgID open command corrupted: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\shell\print\command`, ""); got.asString() != `"C:\TestApp\testapp.exe" --print "%1"` {
			t.Fatalf("ProgID sibling print verb lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, capPath, "ApplicationName"); got.asString() != "Custom Test App" {
			t.Fatalf("ApplicationName lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, capPath+`\FileAssociations`, ".md"); got.asString() != "com.example.testapp.md" {
			t.Fatalf("FileAssociations lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, capPath+`\URLAssociations`, "testscheme"); got.asString() != "Custom.Scheme.ProgID" {
			t.Fatalf("URLAssociations\\testscheme corrupted: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, mgr.registeredApplicationsPath(), "com.example.testapp"); got.asString() != `Software\Custom\Capabilities` {
			t.Fatalf("RegisteredApplications entry corrupted: %+v", got)
		}
	})

	t.Run("partial pre-existing ProgID removes only added keys and values", func(t *testing.T) {
		mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
		mgr.lookupRoute = func(string, string) (string, bool, error) {
			return `D:\Program Files\OtherClient\OtherClient.exe`, false, nil
		}

		progPath := mgr.progIDClassPath("com.example.testapp", "testscheme")
		writeTestString(t, progPath, "FriendlyTypeName", "Custom Partial")
		writeTestString(t, progPath+`\shell\print\command`, "", `"C:\TestApp\testapp.exe" --print "%1"`)

		_, assoc, _, err := mgr.defaultAssociation("testscheme")
		if err != nil {
			t.Fatalf("defaultAssociation failed: %v", err)
		}
		if err := mgr.claim("testscheme"); err != nil {
			t.Fatalf("claim failed: %v", err)
		}
		if !registryKeyExists(registry.CURRENT_USER, progPath+`\shell\open\command`) {
			t.Fatal("claim did not add missing shell\\open\\command under ProgID")
		}
		if err := mgr.release("testscheme", assoc); err != nil {
			t.Fatalf("release failed: %v", err)
		}

		if got := readRegistryRawValue(registry.CURRENT_USER, progPath, "FriendlyTypeName"); got.asString() != "Custom Partial" {
			t.Fatalf("FriendlyTypeName lost after release: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\shell\print\command`, ""); got.asString() != `"C:\TestApp\testapp.exe" --print "%1"` {
			t.Fatalf("sibling shell\\print verb lost after release: %+v", got)
		}
		if registryKeyExists(registry.CURRENT_USER, progPath+`\DefaultIcon`) {
			t.Fatal("added DefaultIcon key was not removed on release")
		}
		if registryKeyExists(registry.CURRENT_USER, progPath+`\shell\open`) {
			t.Fatal("added shell\\open key was not removed on release")
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath, ""); got.Present {
			t.Fatalf("added ProgID default value remained after release: %+v", got)
		}
		if registryKeyExists(registry.CURRENT_USER, mgr.capabilitiesPath("com.example.testapp")) {
			t.Fatal("added Capabilities key remained after release")
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, mgr.registeredApplicationsPath(), "com.example.testapp"); got.Present {
			t.Fatalf("added RegisteredApplications entry remained after release: %+v", got)
		}
	})

	t.Run("release with empty previous preserves pre-existing custom ProgID", func(t *testing.T) {
		mgr, _ := newTestSchemeManager(t, "com.example.testapp", "Test App")
		mgr.lookupRoute = func(string, string) (string, bool, error) {
			return `D:\Program Files\OtherClient\OtherClient.exe`, false, nil
		}

		progPath := mgr.progIDClassPath("com.example.testapp", "testscheme")
		writeTestString(t, progPath, "", "URL:CustomTestApp")
		writeTestString(t, progPath, "FriendlyTypeName", "User Customized")
		writeTestString(t, progPath+`\DefaultIcon`, "", `"C:\Custom\icon.ico",1`)
		writeTestString(t, progPath+`\shell\open\command`, "", `"C:\TestApp\testapp.exe" --custom "%1"`)
		writeTestString(t, progPath+`\shell\print\command`, "", `"C:\TestApp\testapp.exe" --print "%1"`)
		capPath := mgr.capabilitiesPath("com.example.testapp")
		writeTestString(t, capPath, "ApplicationName", "Custom Test App")
		writeTestString(t, capPath+`\URLAssociations`, "testscheme", "Custom.Scheme.ProgID")
		writeTestString(t, mgr.registeredApplicationsPath(), "com.example.testapp", `Software\Custom\Capabilities`)

		if err := mgr.claim("testscheme"); err != nil {
			t.Fatalf("claim failed: %v", err)
		}
		if err := mgr.release("testscheme", ""); err != nil {
			t.Fatalf("release failed: %v", err)
		}

		if got := readRegistryRawValue(registry.CURRENT_USER, progPath, "FriendlyTypeName"); got.asString() != "User Customized" {
			t.Fatalf("FriendlyTypeName lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\DefaultIcon`, ""); got.asString() != `"C:\Custom\icon.ico",1` {
			t.Fatalf("DefaultIcon lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\shell\open\command`, ""); got.asString() != `"C:\TestApp\testapp.exe" --custom "%1"` {
			t.Fatalf("custom open command lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, progPath+`\shell\print\command`, ""); got.asString() != `"C:\TestApp\testapp.exe" --print "%1"` {
			t.Fatalf("sibling print verb lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, capPath+`\URLAssociations`, "testscheme"); got.asString() != "Custom.Scheme.ProgID" {
			t.Fatalf("URLAssociations\\testscheme lost: %+v", got)
		}
		if got := readRegistryRawValue(registry.CURRENT_USER, mgr.registeredApplicationsPath(), "com.example.testapp"); got.asString() != `Software\Custom\Capabilities` {
			t.Fatalf("RegisteredApplications entry lost: %+v", got)
		}
	})
}

func TestSchemeManagerReleaseKeepsEditsToExistingValues(t *testing.T) {
	const id = "com.example.testapp"
	m, _ := newTestSchemeManager(t, id, "Test App")
	claimed := false
	m.lookupRoute = func(_, exe string) (string, bool, error) {
		if claimed {
			return exe, true, nil
		}
		return "C:\\Other\\app.exe", false, nil
	}
	base := m.schemeClassPath("testscheme")
	capPath := m.capabilitiesPath(id)
	writeTestString(t, base, "", "Original")
	writeTestString(t, capPath, "ApplicationName", "Installer")
	writeTestString(t, m.registeredApplicationsPath(), id, "Old")
	_, previous, _, err := m.defaultAssociation("testscheme")
	if err != nil {
		t.Fatal(err)
	}
	claimed = true
	if err := m.claim("testscheme"); err != nil {
		t.Fatal(err)
	}
	writeTestString(t, base, "", "Edited")
	writeTestString(t, capPath, "ApplicationName", "Renamed")
	writeTestString(t, m.registeredApplicationsPath(), id, "New")
	if err := m.release("testscheme", previous); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ path, name, want string }{{base, "", "Edited"}, {capPath, "ApplicationName", "Renamed"}, {m.registeredApplicationsPath(), id, "New"}} {
		if got := readRegistryRawValue(registry.CURRENT_USER, item.path, item.name).asString(); got != item.want {
			t.Errorf("%s: got %q, want %q", item.name, got, item.want)
		}
	}
}
