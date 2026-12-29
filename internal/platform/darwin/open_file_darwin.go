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

// The bridge supplies a fresh slice of nonempty paths for each event. Deliver
// one path at a time to a legacy handler: it may replace or remove itself.
// A batch handler gets the entire remaining batch, including during replay.
func deliverOpenFiles(paths []string) {
	for len(paths) != 0 {
		openFiles.Lock()
		batch, single := openFiles.batchHandler, openFiles.handler
		if batch == nil && single == nil {
			// The startup limit counts documents, not AppKit callbacks. Keep
			// only the accepted prefix so a large batch is not retained.
			remaining := maxPendingFiles
			for _, pending := range openFiles.pending {
				remaining -= len(pending)
			}
			if remaining > 0 {
				keep := paths[:min(remaining, len(paths))]
				openFiles.pending = append(openFiles.pending, append([]string(nil), keep...))
			}
			openFiles.Unlock()
			return
		}
		openFiles.Unlock()
		if batch != nil {
			batch(paths)
			return
		}
		single(paths[0])
		paths = paths[1:]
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
	for _, batch := range pending {
		deliverOpenFiles(batch)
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
	for _, batch := range pending {
		deliverOpenFiles(batch)
	}
}
