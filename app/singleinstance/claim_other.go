//go:build !darwin && !windows && !linux && viva_host && !js

package singleinstance

import "errors"

var errUnsupportedHost = errors.New("singleinstance: unsupported without a registered host claimer")

func defaultClaim(string, []string, bool, func(args []string)) (func(), bool, error) {
	return nil, false, errUnsupportedHost
}
