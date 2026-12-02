//go:build viva_host || ((!darwin || ios) && !windows && !linux)

package audio

func platformInputDevice(Format) (inputDevice, error) { return nil, ErrInputUnsupported }
