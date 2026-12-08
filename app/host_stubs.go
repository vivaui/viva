//go:build viva_host

package app

import (
	"fmt"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func defaultCheckNativeApplicationThread() error                      { return nil }
func defaultWatchDesktopSettings(*gfx.Canvas, *platform.Waker) func() { return func() {} }
func defaultNativePreventSleep(string) (func(), error) {
	return nil, ErrSleepPreventionUnavailable
}
func defaultNativeReduceMotion() bool                 { return false }
func defaultNativeTextEngine() gfx.TextEngine         { return nil }
func defaultNativePreferredLanguages() []string       { return nil }
func defaultNativeClipboardText() (string, error)     { return "", ErrUnsupported }
func defaultNativeSetClipboardText(string) error      { return ErrUnsupported }
func defaultNativeHasClipboardImage() bool            { return false }
func defaultNativeClipboardImagePNG() ([]byte, error) { return nil, ErrUnsupported }
func defaultNativeSetClipboardImage([]byte) error     { return ErrUnsupported }
func defaultNativeSetClipboardFilePromises([]FilePromise, func()) error {
	return ErrUnsupported
}
func defaultNativeSetSensitiveClipboardText(string) (func() (bool, error), error) {
	return nil, ErrUnsupported
}
func defaultNativeSetRectangularClipboardText(value string) error {
	return nativeSetClipboardText(value)
}
func defaultNativeClipboardTextWithFormat() (string, bool, error) {
	value, err := nativeClipboardText()
	return value, false, err
}
func defaultNativeStartFileDrag([]string, FileDragEffect) error { return ErrUnsupported }
func defaultNativeStartFilePromiseDrag([]FilePromise) error     { return ErrUnsupported }
func defaultNativeOnClipboardChange(func()) error               { return ErrUnsupported }
func defaultNativeSetCursor(Cursor) error                       { return ErrUnsupported }
func defaultNativeSetCursorImage(*gfx.CursorImage) error        { return ErrUnsupported }
func defaultNativeOpenFiles(OpenFileOptions) ([]string, error)  { return nil, ErrUnsupported }
func defaultNativeOpenDirectories(OpenDirectoryOptions, bool) ([]string, error) {
	return nil, ErrUnsupported
}
func defaultNativeSaveFile(SaveFileOptions) (string, error) { return "", ErrUnsupported }
func defaultNativeOpenURL(string) error                     { return ErrUnsupported }
func defaultNativeOpenWith(string, string) error            { return ErrUnsupported }
func defaultNativeOpenInBrowser(string) error {
	return fmt.Errorf("%w: OpenPathInBrowser", ErrUnsupported)
}
func defaultNativePlaySystemSound(SystemSound) error   { return ErrUnsupported }
func defaultNativeSendNotification(Notification) error { return ErrUnsupported }
func defaultNativeShowNotification(Notification, NotificationEvents) (func(), error) {
	return nil, ErrUnsupported
}
func defaultNativeStoreSecret(string, string, []byte) error { return ErrSecretStoreUnavailable }
func defaultNativeLoadSecret(string, string) ([]byte, error) {
	return nil, ErrSecretStoreUnavailable
}
func defaultNativeDeleteSecret(string, string) error       { return ErrSecretStoreUnavailable }
func defaultNativeEnableCrashDumps(string) (string, error) { return "", ErrUnsupported }
func defaultNativeShowFatalError(string, string)           {}
func defaultNativeMonospaceFamilies() []string             { return nil }
func defaultNativeFontFamilies() []string                  { return nil }
func defaultNativeFontWeights(string) []int                { return nil }
func defaultNativeAppearance() Appearance                  { return AppearanceUnknown }
func defaultNativeWatchAppearance()                        {}
func defaultNativeSetAppearance(Appearance)                {}
func defaultNativeSetPrimarySelection(string) error        { return ErrUnsupported }
func defaultNativePrimarySelection() (string, error)       { return "", ErrUnsupported }
func defaultNativeSchemeHandlerAvailable(string) (bool, error) {
	return false, ErrUnsupported
}
func defaultNativeFileIcon(string, int) ([]byte, error) { return nil, ErrUnsupported }
func defaultNativeHighContrast() bool                   { return false }
func defaultNativeTextMenus() bool                      { return false }
func defaultNativeElevated() bool                       { return false }
func defaultNativeStartElevated(string, []string) error {
	return fmt.Errorf("%w: elevated start", ErrUnsupported)
}
func defaultRunNative(platform.Config) error { return ErrUnsupported }
func defaultRunNativeApplication(platform.ApplicationStart) error {
	return ErrUnsupported
}
func defaultNativeClipboardFiles() ([]string, error)     { return nil, ErrUnsupported }
func defaultNativeSetClipboardFiles([]string) error      { return ErrUnsupported }
func defaultNativeSetClipboardHTML(string, string) error { return ErrUnsupported }
func defaultNativeSaveFileWithCheckbox(SaveFileOptions, SaveFileCheckbox) (SaveFileSelection, error) {
	return SaveFileSelection{}, ErrUnsupported
}
func defaultNativeRevealPath(string) error { return ErrUnsupported }
func defaultNativeRegisterGlobalShortcut(GlobalShortcut, func()) (func(), error) {
	return nil, ErrUnsupported
}
