//go:build darwin || windows || linux || (viva_host && !js)

package singleinstance

import (
	"errors"
	"slices"
	"testing"
)

func TestUseClaimerCoordinatesInstancesAndReleases(t *testing.T) {
	var (
		closed    int
		forwarded []string
		handler   func([]string)
	)
	release := UseClaimer(func(id string, args []string, onLaunch func([]string)) (func(), bool, error) {
		if handler == nil {
			handler = onLaunch
			return func() {
				closed++
				handler = nil
			}, true, nil
		}
		handler(args)
		return nil, false, nil
	})
	t.Cleanup(release)

	if _, _, err := SingleInstance("", nil, func([]string) {}); err == nil {
		t.Fatal("empty id was accepted")
	}
	if _, _, err := SingleInstance("dev.viva.test", nil, nil); err == nil {
		t.Fatal("nil handler was accepted")
	}

	claim, primary, err := SingleInstance("dev.viva.test", nil, func(args []string) {
		forwarded = append(forwarded, args...)
	})
	if err != nil || !primary || claim == nil {
		t.Fatalf("first SingleInstance = (%v, %v, %v), want primary", claim, primary, err)
	}
	other, primary, err := SingleInstance("dev.viva.test", []string{"open", "doc.md"}, func([]string) {})
	if err != nil || primary || other != nil {
		t.Fatalf("second SingleInstance = (%v, %v, %v), want secondary", other, primary, err)
	}
	if !slices.Equal(forwarded, []string{"open", "doc.md"}) {
		t.Fatalf("forwarded = %v, want [open doc.md]", forwarded)
	}
	claim.Close()
	claim.Close()
	if closed != 1 {
		t.Fatalf("close count = %d, want 1", closed)
	}

	// Older release must not clear a newer claimer.
	boom := errors.New("host claimer failed")
	release2 := UseClaimer(func(string, []string, func([]string)) (func(), bool, error) {
		return nil, false, boom
	})
	t.Cleanup(release2)
	release()
	release()
	if _, _, err := SingleInstance("dev.viva.test", nil, func([]string) {}); !errors.Is(err, boom) {
		t.Fatalf("SingleInstance with newer claimer = %v, want %v", err, boom)
	}
}
