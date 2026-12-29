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

func TestOpenFilesRechecksHandlerAfterEachDocument(t *testing.T) {
	app := &nativeApplication{}
	defer app.SetOpenFileHandler(nil)
	defer app.SetOpenFilesHandler(nil)
	for _, pending := range []bool{false, true} {
		var got []string
		deliver := func() { deliverOpenFiles([]string{"/a", "/b", "/c", "/d"}) }
		if pending {
			deliver()
		}
		app.SetOpenFileHandler(func(path string) {
			got = append(got, "first:"+path)
			app.SetOpenFileHandler(func(path string) {
				got = append(got, "second:"+path)
				app.SetOpenFileHandler(nil)
			})
		})
		if !pending {
			deliver()
		}
		if want := []string{"first:/a", "second:/b"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("pending=%t got %q, want %q", pending, got, want)
		}
		var batches [][]string
		app.SetOpenFilesHandler(func(paths []string) { batches = append(batches, paths) })
		if want := [][]string{{"/c", "/d"}}; !reflect.DeepEqual(batches, want) {
			t.Fatalf("pending=%t resumed with %q, want %q", pending, batches, want)
		}
		app.SetOpenFilesHandler(nil)
	}
}

func TestOpenFilesLimitCountsPendingPathsOnly(t *testing.T) {
	app := &nativeApplication{}
	defer app.SetOpenFilesHandler(nil)
	paths := make([]string, maxPendingFiles+1)
	for i := range paths {
		paths[i] = "/file"
	}
	deliverOpenFiles(paths[:maxPendingFiles-1])
	deliverOpenFiles([]string{"/last", "/over"})
	deliverOpenFile("/ignored")
	var batches [][]string
	app.SetOpenFilesHandler(func(paths []string) { batches = append(batches, paths) })
	deliverOpenFiles(paths)
	if want := [][]string{paths[:maxPendingFiles-1], {"/last"}, paths}; !reflect.DeepEqual(batches, want) {
		t.Fatalf("got %q, want %q", batches, want)
	}
}

func TestOpenFilesUnregisterDuringReplay(t *testing.T) {
	app := &nativeApplication{}
	defer app.SetOpenFileHandler(nil)
	defer app.SetOpenFilesHandler(nil)
	deliverOpenFiles([]string{"/a", "/b"})
	deliverOpenFiles([]string{"/c", "/d"})
	var batches [][]string
	var singles []string
	app.SetOpenFilesHandler(func(paths []string) {
		batches = append(batches, paths)
		app.SetOpenFileHandler(func(path string) { singles = append(singles, path) })
		app.SetOpenFilesHandler(nil)
	})
	deliverOpenFile("/e")
	if !reflect.DeepEqual(batches, [][]string{{"/a", "/b"}}) || !reflect.DeepEqual(singles, []string{"/c", "/d", "/e"}) {
		t.Fatalf("batches %q, singles %q", batches, singles)
	}
}
