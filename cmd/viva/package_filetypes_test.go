package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vivaui/viva/tools/manifest"
)

func TestUTIOnlyFileTypesAreMacOnly(t *testing.T) {
	kinds := []manifest.FileType{
		{Name: "Markdown", Extensions: []string{"md"}, MIME: "text/markdown"},
		{Name: "Folder", UTI: "public.folder"},
	}
	if got := macFileTypes(kinds); len(got) != 2 || got[1].UTI != "public.folder" {
		t.Fatalf("mac file types = %+v", got)
	}
	if got := linuxFileTypes(kinds); len(got) != 1 || got[0].MIME != "text/markdown" {
		t.Fatalf("linux file types = %+v", got)
	}
	if got := windowsFileTypes(kinds); len(got) != 1 || len(got[0].Extensions) != 1 {
		t.Fatalf("windows file types = %+v", got)
	}
}

func TestFileTypesFollowPlatforms(t *testing.T) {
	kinds := []manifest.FileType{
		{Name: "Markdown", Extensions: []string{"md", "markdown"}, MIME: "application/x-fixture-app-md", UTI: "net.daringfireball.markdown", Platforms: []string{"darwin", "windows"}},
		{Name: "Folder", UTI: "public.folder"},
		{Name: "Notes", Extensions: []string{"note"}, MIME: "application/x-fixture-app-note"},
	}
	if got := macFileTypes(kinds); len(got) != 3 || got[0].UTI != "net.daringfireball.markdown" || got[1].UTI != "public.folder" {
		t.Fatalf("mac file types = %+v", got)
	}
	if got := linuxFileTypes(kinds); len(got) != 1 || got[0].MIME != "application/x-fixture-app-note" {
		t.Fatalf("linux file types = %+v", got)
	}
	if got := windowsFileTypes(kinds); len(got) != 2 || len(got[0].Extensions) != 2 || got[1].Name != "Notes" {
		t.Fatalf("windows file types = %+v", got)
	}
}

func TestReportOpeningOmitsUTIOnlyTypes(t *testing.T) {
	var output bytes.Buffer
	reportOpening(&output, manifest.App{FileTypes: []manifest.FileType{{Name: "Folder", UTI: "public.folder"}}}, "darwin", false)
	if output.Len() != 0 {
		t.Fatalf("UTI-only opening report = %q", output.String())
	}
	output.Reset()
	reportOpening(&output, manifest.App{FileTypes: []manifest.FileType{
		{Name: "Markdown", Extensions: []string{"md"}},
		{Name: "Folder", UTI: "public.folder"},
	}}, "darwin", false)
	if got := output.String(); !strings.Contains(got, ".md") || strings.Contains(got, "Folder") {
		t.Fatalf("opening report = %q", got)
	}
}

func TestReportOpeningFollowsTarget(t *testing.T) {
	app := manifest.App{
		FileTypes: []manifest.FileType{
			{Name: "Markdown", Extensions: []string{"md"}, Platforms: []string{"darwin", "windows"}},
			{Name: "Notes", Extensions: []string{"note"}},
		},
		URLSchemes: []string{"notes"},
	}
	for target, want := range map[string]string{
		"darwin":  ".md .note notes://",
		"windows": ".md .note notes://",
		"linux":   ".note notes://",
	} {
		var output bytes.Buffer
		reportOpening(&output, app, target, false)
		if got := output.String(); !strings.Contains(got, "opens    "+want+"\n") {
			t.Errorf("%s opening report = %q, want %q", target, got, want)
		}
	}
}
