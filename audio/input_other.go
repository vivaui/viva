//go:build (!darwin || ios) && !windows && !linux && !js

package audio

func platformInputDevice(Format) (inputDevice, error) { return nil, ErrInputUnsupported }
