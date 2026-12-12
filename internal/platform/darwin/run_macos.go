//go:build darwin && !ios

package darwin

/*
#include "native.h"
*/
import "C"

import "github.com/vivaui/viva/internal/platform"

// CheckApplicationThread checks the Cocoa startup requirement before any call
// that would otherwise wait for the main dispatch queue.
func CheckApplicationThread() error {
	return nativeStatusError(C.viva_application_check_thread())
}

// Run enters the Cocoa event loop with one window.
func Run(config Config) error {
	return RunApplication(func(application platform.Application) error {
		_, err := application.OpenWindow(config)
		return err
	})
}

// The layer gives back its burst drawable after the same idle delay as every
// other renderer's trim.
func init() { C.viva_set_idle_trim(C.double(platform.IdleTrimDelay.Seconds())) }

// RunApplication enters one Cocoa event loop for every window opened by start.
func RunApplication(start platform.ApplicationStart) error {
	if status := C.viva_application_begin(); status != 0 {
		return nativeStatusError(status)
	}
	startApplicationPosts()
	defer stopApplicationPosts()
	application := &nativeApplication{}
	defer application.SetQuitRequestHandler(nil)
	defer application.SetReopenHandler(nil)
	defer application.installDockMenu(nil)
	if err := start(application); err != nil {
		C.viva_application_close_all()
		startApplicationEventLoopPosts()
		_ = C.viva_application_run()
		return err
	}
	startApplicationEventLoopPosts()
	status := C.viva_application_run()
	if application.firstErr != nil {
		return application.firstErr
	}
	return nativeStatusError(status)
}
