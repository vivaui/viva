//go:build darwin

package darwin

import "sync"

// Files the system opens the application with arrive on the event-loop thread,
// possibly before the application has said what to do with them (the documents
// that launched it): those wait here as batches until it has.
var openFiles struct {
	sync.Mutex
	handler      func(string)
	batchHandler func([]string)
	pending      [][]string
}

const maxPendingFiles = 32

func deliverOpenFile(path string) {
	if path == "" {
		return
	}
	deliverOpenFiles([]string{path})
}

func deliverOpenFiles(paths []string) {
	var batch []string
	for _, path := range paths {
		if path != "" {
			batch = append(batch, path)
		}
	}
	if len(batch) == 0 {
		return
	}
	openFiles.Lock()
	batchHandler := openFiles.batchHandler
	handler := openFiles.handler
	if batchHandler == nil && handler == nil {
		if len(openFiles.pending) < maxPendingFiles {
			openFiles.pending = append(openFiles.pending, batch)
		}
		openFiles.Unlock()
		return
	}
	openFiles.Unlock()
	if batchHandler != nil {
		batchHandler(append([]string(nil), batch...))
		return
	}
	for _, path := range batch {
		handler(path)
	}
}

// SetOpenFileHandler sets who receives each document the system opens this
// application with, and delivers any that arrived first. It runs on the
// event-loop thread.
func (application *nativeApplication) SetOpenFileHandler(handler func(string)) {
	openFiles.Lock()
	openFiles.handler = handler
	var pending [][]string
	if handler != nil {
		pending = openFiles.pending
		openFiles.pending = nil
	}
	openFiles.Unlock()
	if handler != nil {
		for _, batch := range pending {
			for _, path := range batch {
				handler(path)
			}
		}
	}
}

// SetOpenFilesHandler sets who receives each batch of documents the system
// opens this application with, preserving the system's batch boundary, and
// delivers any batches that arrived first. It runs on the event-loop thread.
func (application *nativeApplication) SetOpenFilesHandler(handler func([]string)) {
	openFiles.Lock()
	openFiles.batchHandler = handler
	var pending [][]string
	if handler != nil {
		pending = openFiles.pending
		openFiles.pending = nil
	}
	openFiles.Unlock()
	if handler != nil {
		for _, batch := range pending {
			handler(append([]string(nil), batch...))
		}
	}
}
