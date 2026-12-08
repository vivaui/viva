//go:build !darwin

package app

import "github.com/vivaui/viva/internal/hostbridge"

func setReopenHandler(config *Config, window *Window) {
	if hostbridge.Selected() != nil {
		config.onReopen = window.Show
	}
}
