//go:build darwin || windows || linux || (js && wasm)

package app

import "sync/atomic"

// HostedServices are the system requests a process whose windows other processes show
// (see HostedDriver) hands on: a file panel must belong to the window the user sees, and
// some systems give the clipboard only to the process with the window in front. A nil
// function reports ErrUnsupported. The functions may be called from any goroutine.
type HostedServices struct {
	ClipboardText     func() (string, error)
	SetClipboardText  func(text string) error
	SetClipboardHTML  func(html, alt string) error
	ClipboardImage    func() (png []byte, err error)
	SetClipboardImage func(png []byte) error
	ClipboardFiles    func() ([]string, error)
	SetClipboardFiles func(paths []string) error
	OpenFiles         func(OpenFileOptions) ([]string, error)
	OpenDirectories   func(OpenDirectoryOptions) ([]string, error)
	SaveFile          func(SaveFileOptions) (string, error)
}

var hostedServices atomic.Pointer[HostedServices]

// UseHostedServices makes the process take those requests to services until it is called
// with nil. Everything else, such as OpenURL, still reaches the system itself. An open
// Driver answers before them.
func UseHostedServices(services *HostedServices) { hostedServices.Store(services) }

// hostedRead and hostedWrite answer a request with the function of the services that
// choose picks. handled is false in a process that uses none.
func hostedRead[Value any](choose func(*HostedServices) func() (Value, error)) (value Value, err error, handled bool) {
	services := hostedServices.Load()
	if services == nil {
		return value, nil, false
	}
	read := choose(services)
	if read == nil {
		return value, ErrUnsupported, true
	}
	value, err = read()
	return value, err, true
}

func hostedWrite[Value any](choose func(*HostedServices) func(Value) error, value Value) (err error, handled bool) {
	services := hostedServices.Load()
	if services == nil {
		return nil, false
	}
	write := choose(services)
	if write == nil {
		return ErrUnsupported, true
	}
	return write(value), true
}

func hostedChoose[Options, Value any](choose func(*HostedServices) func(Options) (Value, error), options Options) (value Value, err error, handled bool) {
	services := hostedServices.Load()
	if services == nil {
		return value, nil, false
	}
	ask := choose(services)
	if ask == nil {
		return value, ErrUnsupported, true
	}
	value, err = ask(options)
	return value, err, true
}
