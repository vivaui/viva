//go:build ((!linux || android) && (!darwin || ios) && !windows) || (darwin && !ios && !cgo)

package filewatch

func openBackend(string, *Watch) (backend, error) { return nil, ErrUnsupported }
