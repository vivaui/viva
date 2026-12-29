//go:build darwin

package darwin

import (
	"net/url"
	"strings"
	"sync"
)

// Links the system opens the application with arrive on the event-loop thread,
// possibly before the application has said what to do with them (a launch by
// link): those wait here until it has.
var openURLs struct {
	sync.Mutex
	handler func(string)
	pending []string
}

const maxPendingURLs = 32

func deliverOpenURL(url string) {
	openURLs.Lock()
	handler := openURLs.handler
	if handler == nil {
		if len(openURLs.pending) < maxPendingURLs {
			openURLs.pending = append(openURLs.pending, url)
		}
		openURLs.Unlock()
		return
	}
	openURLs.Unlock()
	handler(url)
}

// routeOpenURL sends what the system handed over as a URL to the handler that
// owns it. AppKit delivers a document the application was opened with through
// the URL callback as a file URL, so file URLs become the paths the open-file
// handler expects; only other schemes reach the link handler.
func routeOpenURL(text string) {
	routeOpenURLs([]string{text})
}

// routeOpenURLs preserves the system's open batch when AppKit delivers multiple
// file URLs in one application:openURLs: call, forwarding all local file paths
// together as a single batch while sending non-file schemes to the URL handler.
func routeOpenURLs(texts []string) {
	var files []string
	var links []string
	for _, text := range texts {
		if path, ok := fileURLPath(text); ok {
			// Until the first batched document, preserve the order in which
			// the single-file and link callbacks used to run. Either callback
			// may change the file registration for the next document.
			if len(files) == 0 {
				openFiles.Lock()
				single, batch := openFiles.handler, openFiles.batchHandler
				openFiles.Unlock()
				if single != nil && batch == nil {
					single(path)
					continue
				}
			}
			files = append(files, path)
			continue
		}
		if text != "" {
			if len(files) == 0 {
				deliverOpenURL(text)
			} else {
				links = append(links, text)
			}
		}
	}
	if len(files) > 0 {
		deliverOpenFiles(files)
	}
	for _, link := range links {
		deliverOpenURL(link)
	}
}

// fileURLPath is the filesystem path a file URL names. A URL with a host other
// than localhost names a file on another machine, which this system cannot open
// by path.
func fileURLPath(text string) (string, bool) {
	parsed, err := url.Parse(text)
	if err != nil || !strings.EqualFold(parsed.Scheme, "file") || parsed.Opaque != "" {
		return "", false
	}
	if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
		return "", false
	}
	if parsed.Path == "" || parsed.Path == "/" {
		return "", false
	}
	return parsed.Path, true
}

// SetOpenURLHandler sets who receives the links the system opens this
// application with, and delivers any that arrived first. It runs on the
// event-loop thread.
func (application *nativeApplication) SetOpenURLHandler(handler func(string)) {
	openURLs.Lock()
	openURLs.handler = handler
	pending := openURLs.pending
	openURLs.pending = nil
	openURLs.Unlock()
	if handler != nil {
		for _, url := range pending {
			handler(url)
		}
	}
}
