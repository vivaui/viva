//go:build darwin || windows || linux

package app

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

type openFilesHost struct {
	fakeHost
	handler func(string)
}

func (host *openFilesHost) SetOpenFileHandler(handler func(string)) {
	host.handler = handler
}

func TestApplicationRoutesOpenedDocuments(t *testing.T) {
	host := &openFilesHost{}
	application := &Application{host: host}
	var got []string
	application.OnOpenFile(func(path string) { got = append(got, path) })
	host.handler("/tmp/notes.md")
	host.handler("/tmp/runbook.markdown")
	if want := []string{"/tmp/notes.md", "/tmp/runbook.markdown"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("opened files = %q, want %q", got, want)
	}
	application.OnOpenFile(nil)
	if host.handler != nil {
		t.Fatal("removing the document handler did not clear it")
	}
}

type openFilesPlatform struct {
	platform.Application
	handler func(string)
}

func (platform *openFilesPlatform) SetOpenFileHandler(handler func(string)) {
	platform.handler = handler
}

func TestNativeHostForwardsOpenedDocuments(t *testing.T) {
	native := &openFilesPlatform{}
	application := &Application{host: nativeHost{native: native}}
	var got []string
	application.OnOpenFile(func(path string) { got = append(got, path) })
	native.handler("/tmp/notes.md")
	if want := []string{"/tmp/notes.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("opened files = %q, want %q", got, want)
	}
}

type openFilesBatchPlatform struct {
	platform.Application
	handler func([]string)
}

func (platform *openFilesBatchPlatform) SetOpenFilesHandler(handler func([]string)) {
	platform.handler = handler
}

func TestNativeHostForwardsOpenedDocumentBatches(t *testing.T) {
	native := &openFilesBatchPlatform{}
	application := &Application{host: nativeHost{native: native}}
	var batches [][]string
	application.OnOpenFiles(func(paths []string) { batches = append(batches, paths) })
	native.handler([]string{"/tmp/dir-a", "/tmp/dir-b"})
	native.handler([]string{"/tmp/dir-c"})
	want := [][]string{{"/tmp/dir-a", "/tmp/dir-b"}, {"/tmp/dir-c"}}
	if !reflect.DeepEqual(batches, want) {
		t.Fatalf("opened batches = %q, want %q", batches, want)
	}
	application.OnOpenFiles(nil)
	if native.handler != nil {
		t.Fatal("removing the batch handler did not clear it")
	}
}

func TestOpenFilesOnSingleDocumentHosts(t *testing.T) {
	check := func(t *testing.T, app *Application, callback *func(string)) {
		t.Helper()
		var got [][]string
		app.OnOpenFiles(func(batch []string) { got = append(got, batch) })
		if *callback == nil {
			t.Fatal("single-file adapter did not register a callback")
		}
		(*callback)("/a")
		(*callback)("/b")
		if want := [][]string{{"/a"}, {"/b"}}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
		app.OnOpenFiles(nil)
		if *callback != nil {
			t.Fatal("single-file adapter retained callback after removal")
		}
	}
	host := &openFilesHost{}
	check(t, &Application{host: host}, &host.handler)
	native := &openFilesPlatform{}
	check(t, &Application{host: nativeHost{native: native}}, &native.handler)
}
