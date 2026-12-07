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

func TestReportOpeningOmitsUTIOnlyTypes(t *testing.T) {
	var output bytes.Buffer
	reportOpening(&output, manifest.App{FileTypes: []manifest.FileType{{Name: "Folder", UTI: "public.folder"}}}, false)
	if output.Len() != 0 {
		t.Fatalf("UTI-only opening report = %q", output.String())
	}
	output.Reset()
	reportOpening(&output, manifest.App{FileTypes: []manifest.FileType{
		{Name: "Markdown", Extensions: []string{"md"}},
		{Name: "Folder", UTI: "public.folder"},
	}}, false)
	if got := output.String(); !strings.Contains(got, ".md") || strings.Contains(got, "Folder") {
		t.Fatalf("opening report = %q", got)
	}
}
