//go:build !viva_host && darwin && !ios

package app

import (
	"errors"
	"fmt"

	darwinplatform "github.com/vivaui/viva/internal/platform/darwin"
)

func defaultNativePreventSleep(reason string) (func(), error) {
	release, err := darwinplatform.PreventSleep(reason)
	if errors.Is(err, darwinplatform.ErrSleepUnavailable) {
		return nil, fmt.Errorf("%w: %v", ErrSleepPreventionUnavailable, err)
	}
	return release, err
}
