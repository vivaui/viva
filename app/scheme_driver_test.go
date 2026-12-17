//go:build darwin || windows || linux

package app

import "testing"

func TestDriverRecordsASchemeURLAndAnswersFromDeclaredHandlers(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if available, err := SchemeHandlerAvailable("vscode"); available || err != nil {
		t.Fatalf("before any declaration: available = %t, err = %v", available, err)
	}
	driver.SetSchemeHandlers("zed", "vscode")
	for scheme, want := range map[string]bool{"vscode": true, "zed": true, "cursor": false} {
		if available, err := SchemeHandlerAvailable(scheme); available != want || err != nil {
			t.Fatalf("%s: available = %t, err = %v; want %t", scheme, available, err, want)
		}
	}
	driver.SetSchemeHandlers("zed")
	if available, _ := SchemeHandlerAvailable("vscode"); available {
		t.Fatal("a later declaration did not replace the earlier one")
	}

	const link = "zed://ssh/prod/srv/app"
	if err := OpenSchemeURL("zed", link); err != nil {
		t.Fatal(err)
	}
	if opened, ok := driver.LastOpenedURL(); !ok || opened != link {
		t.Fatalf("recorded = %q, %t; want %q", opened, ok, link)
	}
	if err := OpenSchemeURL("vscode", "zed://x"); err == nil {
		t.Fatal("a link for another scheme was accepted")
	}
}

func TestDriverRoutesClaimsAndReleasesAScheme(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	route, err := DefaultSchemeRoute("testscheme")
	if err != nil {
		t.Fatal(err)
	}
	if route.Handler != "" || route.ThisApp {
		t.Fatalf("unset route = %+v", route)
	}

	driver.SetSchemeRoute("testscheme", SchemeRoute{Handler: "com.example.otherclient"})
	if route, _ = DefaultSchemeRoute("testscheme"); route.ThisApp || route.Handler != "com.example.otherclient" {
		t.Fatalf("route to another app = %+v", route)
	}

	if err := ClaimSchemeHandler("testscheme"); err != nil {
		t.Fatal(err)
	}
	if route, _ = DefaultSchemeRoute("testscheme"); !route.ThisApp {
		t.Fatalf("after claim route = %+v", route)
	}

	if err := ReleaseSchemeHandler("testscheme", "com.example.otherclient"); err != nil {
		t.Fatal(err)
	}
	if route, _ = DefaultSchemeRoute("testscheme"); route.ThisApp || route.Handler != "com.example.otherclient" {
		t.Fatalf("after releasing back = %+v", route)
	}

	if err := ReleaseSchemeHandler("testscheme", ""); err != nil {
		t.Fatal(err)
	}
	if route, _ = DefaultSchemeRoute("testscheme"); route.ThisApp || route.Handler != "" {
		t.Fatalf("after clearing = %+v", route)
	}

	driver.SetSchemeRoute("testscheme", SchemeRoute{Handler: `D:\OtherClient\OtherClient.exe`, Association: "opaque-assoc"})
	if err := ClaimSchemeHandler("testscheme"); err != nil {
		t.Fatal(err)
	}
	if err := ReleaseSchemeHandler("testscheme", "opaque-assoc"); err != nil {
		t.Fatal(err)
	}
	if route, _ = DefaultSchemeRoute("testscheme"); route.ThisApp || route.Handler != `D:\OtherClient\OtherClient.exe` || route.Association != "opaque-assoc" {
		t.Fatalf("after releasing association = %+v", route)
	}

	if err := OpenSchemeSettings("testscheme"); err != nil {
		t.Fatal(err)
	}
	if opened, ok := driver.LastOpenedSchemeSettings(); !ok || opened != "testscheme" {
		t.Fatalf("LastOpenedSchemeSettings = %q, %t; want testscheme, true", opened, ok)
	}
}
