package platform

import "errors"

// ErrCanceled reports that the user dismissed a file picker.
var ErrCanceled = errors.New("platform: operation canceled")

// FileFilter describes one file picker filter. Pattern follows the native
// pickers: one or more glob patterns separated by semicolons.
type FileFilter struct {
	Name    string
	Pattern string
}

// OpenFilesOptions describes an open-file picker.
type OpenFilesOptions struct {
	Title         string
	Filters       []FileFilter
	AllowMultiple bool
}

// OpenDirectoryOptions describes a directory picker.
type OpenDirectoryOptions struct {
	Title           string
	ShowHiddenFiles bool
}

// SaveFileOptions describes a save-file picker.
type SaveFileOptions struct {
	Title            string
	SuggestedName    string
	DefaultExtension string
	Filters          []FileFilter
}

// FileRef is a file the user chose. Name, Size, MIME and IsDir are known
// without reading; Read delivers bytes asynchronously so a browser can settle
// its Promise without blocking the event loop. A directory cannot be read.
type FileRef interface {
	Name() string
	Size() int64
	MIME() string
	IsDir() bool
	Read(offset int64, length int, done func([]byte, error)) error
}

// FileSink is a writable file the user chose. Writes append; Close commits the
// file or, for a browser download, starts it. Abort discards what was written
// and leaves no file behind: a transfer the user stopped or the server broke
// has no complete result to keep. done runs exactly once, and Close or Abort
// settles the sink for good.
type FileSink interface {
	Name() string
	Write(data []byte, done func(error)) error
	Close(done func(error)) error
	Abort(done func(error)) error
}
