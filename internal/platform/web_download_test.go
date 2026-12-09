package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadFileName(t *testing.T) {
	for _, test := range []struct {
		suggested, address, want string
	}{
		{"report.pdf", "https://example.com/files/other.zip", "report.pdf"},
		{"", "https://example.com/files/a%20b.txt?x=1", "a b.txt"},
		{"", "https://example.com/", "download"},
		{"", "https://example.com", "download"},
		{"", "https://example.com/a.txt#frag", "a.txt"},
		{"", "https://example.com/a%zz.txt", "a%zz.txt"},
		{"", "", "download"},
		{"../../evil.sh", "", "evil.sh"},
		{`a\b\c.txt`, "", "c.txt"},
		{`bad:name?.txt`, "", "bad_name_.txt"},
		{"..", "", "download"},
		{"CON", "", "_CON"},
		{"con.txt", "", "_con.txt"},
		{"  report.pdf  ", "", "report.pdf"},
	} {
		if got := DownloadFileName(test.suggested, test.address); got != test.want {
			t.Errorf("DownloadFileName(%q, %q) = %q, want %q", test.suggested, test.address, got, test.want)
		}
	}
}

func TestFreeDownloadPathNeverOverwrites(t *testing.T) {
	folder := t.TempDir()
	if got, want := FreeDownloadPath(folder, "report.pdf"), filepath.Join(folder, "report.pdf"); got != want {
		t.Fatalf("a free name = %q, want %q", got, want)
	}
	for _, name := range []string{"report.pdf", "report (1).pdf", "notes"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := FreeDownloadPath(folder, "report.pdf"), filepath.Join(folder, "report (2).pdf"); got != want {
		t.Errorf("a taken name = %q, want %q", got, want)
	}
	if got, want := FreeDownloadPath(folder, "notes"), filepath.Join(folder, "notes (1)"); got != want {
		t.Errorf("a taken name without an extension = %q, want %q", got, want)
	}
}

func TestAllowDownloadPolicy(t *testing.T) {
	if AllowDownload(WebViewConfig{}, "https://example.com/a.pdf") {
		t.Fatal("nil Download and nil DownloadDestination must refuse downloads")
	}

	destCalled := false
	cfg := WebViewConfig{
		Download: func(string) bool { return false },
		DownloadDestination: func(string, string) string {
			destCalled = true
			return "/tmp/should-not-run.pdf"
		},
	}
	if AllowDownload(cfg, "https://example.com/a.pdf") {
		t.Fatal("Download returning false must refuse download even when DownloadDestination is set")
	}
	if destCalled {
		t.Fatal("DownloadDestination ran after Download returned false")
	}

	onlyDest := WebViewConfig{
		DownloadDestination: func(string, string) string { return "/tmp/ok.pdf" },
	}
	if !AllowDownload(onlyDest, "https://example.com/a.pdf") {
		t.Fatal("DownloadDestination alone must allow download to reach destination callback")
	}

	bothAllow := WebViewConfig{
		Download:            func(string) bool { return true },
		DownloadDestination: func(string, string) string { return "/tmp/ok.pdf" },
	}
	if !AllowDownload(bothAllow, "https://example.com/a.pdf") {
		t.Fatal("Download returning true with DownloadDestination set must allow download")
	}
}

func TestPrepareAndCommitDownloadDestination(t *testing.T) {
	folder := t.TempDir()

	// Reject empty, relative, trailing-separator, and existing directory destinations.
	for _, invalid := range []string{"", "   ", "report.pdf", "sub/report.pdf", "../report.pdf", folder, folder + string(filepath.Separator)} {
		if finalPath, tempPath, ok := PrepareDownloadDestination(invalid); ok {
			t.Fatalf("PrepareDownloadDestination(%q) succeeded with (%q, %q), want rejection", invalid, finalPath, tempPath)
		}
	}

	// Failed/cancelled download leaves an existing file completely untouched.
	target := filepath.Join(folder, "existing.txt")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	finalPath, tempPath, ok := PrepareDownloadDestination(target)
	if !ok || finalPath != target || tempPath == target || filepath.Dir(tempPath) != folder {
		t.Fatalf("PrepareDownloadDestination(%q) = (%q, %q, %v)", target, finalPath, tempPath, ok)
	}
	if err := os.WriteFile(tempPath, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	CleanupDownloadTemp(tempPath)
	if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temp file %q was not removed after cleanup", tempPath)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "original" {
		t.Fatalf("existing file after failed download = %q, %v; want original", got, err)
	}

	// Completed download atomically replaces the existing file.
	finalPath, tempPath, ok = PrepareDownloadDestination(target)
	if !ok {
		t.Fatalf("PrepareDownloadDestination(%q) failed", target)
	}
	if err := os.WriteFile(tempPath, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CommitDownloadDestination(tempPath, finalPath); err != nil {
		t.Fatalf("CommitDownloadDestination failed: %v", err)
	}
	if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temp file %q still exists after commit", tempPath)
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "replacement" {
		t.Fatalf("existing file after commit = %q, %v; want replacement", got, err)
	}
}
