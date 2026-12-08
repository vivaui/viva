//go:build !viva_host && !darwin && !windows

package app

func defaultNativeFileIcon(string, int) ([]byte, error) { return nil, ErrUnsupported }
