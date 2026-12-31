package linux

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/internal/dbus"
)

func TestTheFileChooserRequestCarriesTheOptionsTheCallerAskedFor(t *testing.T) {
	const directory = "/tmp/上传 files"
	request, err := openFilePortalRequest(OpenFileOptions{
		Title: "Pick", InitialDirectory: directory, AllowMultiple: true,
		Filters: []FileFilter{{Name: "Images", Pattern: "*.png;*.jpg"}, {Name: "All", Pattern: "*"}},
	}, "x11:2a")
	if err != nil {
		t.Fatal(err)
	}
	decoder := dbus.NewDecoder(encodeFileRequest(request, "tok"))
	if parent, title := decoder.String(), decoder.String(); parent != "x11:2a" || title != "Pick" {
		t.Fatalf("parent %q title %q", parent, title)
	}
	seen := map[string]bool{}
	end := decoder.ArrayLength(8)
	for decoder.Pos() < end && decoder.Err() == nil {
		decoder.Align(8)
		key, signature := decoder.String(), decoder.Signature()
		seen[key] = true
		switch key {
		case "handle_token":
			if signature != "s" || decoder.String() != "tok" {
				t.Fatal("handle_token is wrong")
			}
		case "multiple", "modal":
			if signature != "b" || !decoder.Bool() {
				t.Fatalf("%s is wrong", key)
			}
		case "current_folder":
			if signature != "ay" {
				t.Fatalf("current_folder signature %q", signature)
			}
			folderEnd := decoder.ArrayLength(1)
			var folder []byte
			for decoder.Pos() < folderEnd && decoder.Err() == nil {
				folder = append(folder, decoder.Byte())
			}
			if string(folder) != directory+"\x00" {
				t.Fatalf("current_folder = %q, want %q", folder, directory+"\x00")
			}
		case "filters":
			if signature != "a(sa(us))" {
				t.Fatalf("filters signature %q", signature)
			}
			var names []string
			var patterns int
			listEnd := decoder.ArrayLength(8)
			for decoder.Pos() < listEnd && decoder.Err() == nil {
				decoder.Align(8)
				names = append(names, decoder.String())
				patternEnd := decoder.ArrayLength(8)
				for decoder.Pos() < patternEnd && decoder.Err() == nil {
					decoder.Align(8)
					if kind := decoder.Uint32(); kind != 0 {
						t.Fatalf("pattern kind %d", kind)
					}
					_ = decoder.String()
					patterns++
				}
			}
			if strings.Join(names, ",") != "Images,All" || patterns != 3 {
				t.Fatalf("filters %v with %d patterns", names, patterns)
			}
		default:
			decoder.Skip(signature)
		}
	}
	if decoder.Err() != nil || !decoder.Done() {
		t.Fatalf("decoder: %v, done %v", decoder.Err(), decoder.Done())
	}
	for _, key := range []string{"handle_token", "modal", "multiple", "filters", "current_folder"} {
		if !seen[key] {
			t.Errorf("option %s is missing", key)
		}
	}
	if seen["directory"] || seen["current_name"] {
		t.Error("an open request carries options of other requests")
	}

	save := encodeFileRequest(portalFileRequest{method: "SaveFile", title: "Save", currentName: "a.txt", multiple: true, directory: true}, "t")
	if !strings.Contains(string(save), "current_name") || strings.Contains(string(save), "multiple") || strings.Contains(string(save), "directory") {
		t.Error("a save request carries the wrong options")
	}
}

func BenchmarkOpenFilePortalRequest(b *testing.B) {
	for _, directory := range []string{"", "/tmp/上传 files"} {
		name := "default"
		if directory != "" {
			name = "initial directory"
		}
		b.Run(name, func(b *testing.B) {
			options := OpenFileOptions{Title: "Pick", InitialDirectory: directory, AllowMultiple: true}
			b.ReportAllocs()
			for b.Loop() {
				request, err := openFilePortalRequest(options, "x11:2a")
				if err != nil {
					b.Fatal(err)
				}
				encodeFileRequest(request, "tok")
			}
		})
	}
}
