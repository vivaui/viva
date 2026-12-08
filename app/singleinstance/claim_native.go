//go:build darwin || windows || linux

package singleinstance

import "github.com/vivaui/viva/internal/instance"

func defaultClaim(id string, args []string, allowForeground bool, onLaunch func(args []string)) (func(), bool, error) {
	inner, primary, err := instance.Claim(id, args, allowForeground, onLaunch)
	if err != nil || !primary {
		return nil, false, err
	}
	return inner.Close, true, nil
}
