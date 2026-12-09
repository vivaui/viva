//go:build darwin && !ios

package darwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestDarwinDecodeDownloadFileNameGBK(t *testing.T) {
	gbkBytes := []byte{0xCF, 0xEE, 0xC4, 0xBF, 0xD6, 0xDC, 0xB1, 0xA8, '.', 'p', 'd', 'f'}
	decoded, ok := darwinDecodeCharset(gbkBytes, "gbk")
	if !ok || decoded != "项目周报.pdf" {
		t.Fatalf("darwinDecodeCharset(gbk) = %q, %v; want 项目周报.pdf, true", decoded, ok)
	}
	// Verify end-to-end decoding of a Latin-1 mojibake GBK Content-Disposition header.
	runes := make([]rune, len(gbkBytes))
	for i, b := range gbkBytes {
		runes[i] = rune(b)
	}
	header := `attachment; filename="` + string(runes) + `"`
	if got := platform.DecodeDownloadFileName(header, string(runes), "https://mail.example/mbox-data?mode=download", darwinDecodeCharset); got != "项目周报.pdf" {
		t.Fatalf("DecodeDownloadFileName = %q, want 项目周报.pdf", got)
	}
}

func TestDarwinDownloadRefusedSkipsDownloadDestination(t *testing.T) {
	destCalled := false
	page := &darwinWeb{
		config: platform.WebViewConfig{
			Download: func(string) bool { return false },
			DownloadDestination: func(string, string) string {
				destCalled = true
				return filepath.Join(t.TempDir(), "should-not-run.pdf")
			},
		},
	}
	if platform.AllowDownload(page.config, "https://example.com/file.pdf") {
		t.Fatal("Download returning false must refuse download")
	}
	if destCalled {
		t.Fatal("DownloadDestination ran after Download returned false")
	}
}

func TestDarwinDownloadDestinationStagesAndAtomicallyReplaces(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(existing, []byte("original-content"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Non-absolute destination is rejected without touching existing files.
	relPage := &darwinWeb{
		config: platform.WebViewConfig{
			DownloadDestination: func(string, string) string { return "relative/report.pdf" },
		},
	}
	if got := darwinResolveDownloadPath(relPage, 9001, dir, "", "report.pdf", "https://example.com/report.pdf"); got != "" {
		t.Fatalf("relative DownloadDestination returned %q, want empty cancellation", got)
	}

	page := &darwinWeb{
		config: platform.WebViewConfig{
			DownloadDestination: func(string, string) string { return existing },
		},
	}

	// Failed download cleans up temp file and preserves original file.
	tempFail := darwinResolveDownloadPath(page, 9002, dir, "", "report.pdf", "https://example.com/report.pdf")
	if tempFail == "" || tempFail == existing {
		t.Fatalf("temp path = %q, want sibling temp path distinct from %q", tempFail, existing)
	}
	if err := os.WriteFile(tempFail, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	darwinFinishDownload(9002, false)
	if _, err := os.Lstat(tempFail); !os.IsNotExist(err) {
		t.Fatalf("failed temp file %q was not cleaned up", tempFail)
	}
	got, err := os.ReadFile(existing)
	if err != nil || string(got) != "original-content" {
		t.Fatalf("existing file after failed download = %q, %v; want original-content", got, err)
	}

	// Completed download atomically replaces the existing file.
	tempOK := darwinResolveDownloadPath(page, 9003, dir, "", "report.pdf", "https://example.com/report.pdf")
	if tempOK == "" || tempOK == existing {
		t.Fatalf("temp path = %q, want sibling temp path distinct from %q", tempOK, existing)
	}
	if err := os.WriteFile(tempOK, []byte("new-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	darwinFinishDownload(9003, true)
	if _, err := os.Lstat(tempOK); !os.IsNotExist(err) {
		t.Fatalf("committed temp file %q still exists", tempOK)
	}
	got, err = os.ReadFile(existing)
	if err != nil || string(got) != "new-content" {
		t.Fatalf("existing file after completed download = %q, %v; want new-content", got, err)
	}
}
