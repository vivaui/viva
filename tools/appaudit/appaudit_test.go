package main

import (
	"bufio"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every line the sample marks with a want comment is reported with that check,
// and nothing else is: allowed lines, conditional frames, background work and
// a directive with no reason behave as the comment on each says.
func TestTheSampleIsReportedWhereItSaysAndNowhereElse(t *testing.T) {
	path := filepath.Join("testdata", "sample", "sample.go")
	want := map[int]string{}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		if _, check, ok := strings.Cut(scanner.Text(), "// want "); ok {
			want[line] = strings.TrimSpace(check)
		}
	}
	file.Close()
	// A directive with no reason allows nothing.
	want[25] = "ticker"

	findings, err := auditFile(token.NewFileSet(), path)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, f := range findings {
		got[f.position.Line] = f.check
	}
	for line, check := range want {
		if got[line] != check {
			t.Errorf("line %d: reported %q, want %q", line, got[line], check)
		}
	}
	for line, check := range got {
		if want[line] == "" {
			t.Errorf("line %d: reported %q, want nothing", line, check)
		}
	}
}

func TestTestFilesAndSkippedFoldersAreNotRead(t *testing.T) {
	files, err := sourceFiles([]string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || strings.Contains(filepath.ToSlash(file), "testdata/") {
			t.Errorf("read %s", file)
		}
	}
}
