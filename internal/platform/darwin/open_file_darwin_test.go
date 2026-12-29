//go:build darwin && !ios

package darwin

import (
	"reflect"
	"testing"
)

func TestFilesThatArriveBeforeTheHandlerAreDeliveredWhenItIsSet(t *testing.T) {
	openFiles.Lock()
	openFiles.handler, openFiles.batchHandler, openFiles.pending = nil, nil, nil
	openFiles.Unlock()
	deliverOpenFile("/tmp/early.md")
	var got []string
	application := &nativeApplication{}
	application.SetOpenFileHandler(func(path string) { got = append(got, path) })
	deliverOpenFile("/tmp/late.markdown")
	if want := []string{"/tmp/early.md", "/tmp/late.markdown"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	application.SetOpenFileHandler(nil)
}

func TestOpenFilesPreservesBatchBoundariesBeforeAndAfterHandler(t *testing.T) {
	openFiles.Lock()
	openFiles.handler, openFiles.batchHandler, openFiles.pending = nil, nil, nil
	openFiles.Unlock()

	deliverOpenFiles([]string{"/tmp/dir-a", "/tmp/dir-b"})
	deliverOpenFiles([]string{"/tmp/dir-c"})

	var batches [][]string
	application := &nativeApplication{}
	application.SetOpenFilesHandler(func(paths []string) {
		batches = append(batches, paths)
	})
	t.Cleanup(func() {
		application.SetOpenFilesHandler(nil)
	})

	deliverOpenFiles([]string{"/tmp/dir-d", "/tmp/dir-e"})
	deliverOpenFile("/tmp/dir-f")

	want := [][]string{
		{"/tmp/dir-a", "/tmp/dir-b"},
		{"/tmp/dir-c"},
		{"/tmp/dir-d", "/tmp/dir-e"},
		{"/tmp/dir-f"},
	}
	if !reflect.DeepEqual(batches, want) {
		t.Fatalf("batches = %q, want %q", batches, want)
	}
}
