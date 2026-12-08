//go:build ((!linux || android) && (!darwin || ios || viva_host) && (!windows || viva_host)) || (darwin && !ios && !cgo && !viva_host)

package filewatch

func openBackend(string, *Watch) (backend, error) { return nil, ErrUnsupported }
