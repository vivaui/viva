//go:build !viva_host && !windows && (!darwin || ios) && (!linux || android) && !(js && wasm)

package app

import (
	"os"

	"github.com/vivaui/viva/gfx"
)

func defaultNativeReduceMotion() bool                                   { return false }
func defaultNativeTextEngine() gfx.TextEngine                           { return nil }
func defaultNativePreferredLanguages() []string                         { return languagesFromEnvironment(os.Getenv) }
func defaultNativeClipboardText() (string, error)                       { return "", ErrUnsupported }
func defaultNativeSetClipboardText(string) error                        { return ErrUnsupported }
func defaultNativeHasClipboardImage() bool                              { return false }
func defaultNativeClipboardImagePNG() ([]byte, error)                   { return nil, ErrUnsupported }
func defaultNativeSetClipboardImage([]byte) error                       { return ErrUnsupported }
func defaultNativeClipboardFiles() ([]string, error)                    { return nil, ErrUnsupported }
func defaultNativeSetClipboardFiles([]string) error                     { return ErrUnsupported }
func defaultNativeSetClipboardFilePromises([]FilePromise, func()) error { return ErrUnsupported }
func defaultNativeOnClipboardChange(func()) error                       { return ErrUnsupported }
func defaultNativeSetCursor(Cursor) error                               { return ErrUnsupported }
func defaultNativeSetCursorImage(*gfx.CursorImage) error                { return ErrUnsupported }
func defaultNativeOpenFiles(OpenFileOptions) ([]string, error)          { return nil, ErrUnsupported }
func defaultNativeOpenDirectories(OpenDirectoryOptions, bool) ([]string, error) {
	return nil, ErrUnsupported
}
func defaultNativeSaveFile(SaveFileOptions) (string, error) { return "", ErrUnsupported }
func defaultNativeSaveFileWithCheckbox(SaveFileOptions, SaveFileCheckbox) (SaveFileSelection, error) {
	return SaveFileSelection{}, ErrUnsupported
}
func defaultNativeOpenURL(string) error                      { return ErrUnsupported }
func defaultNativeRevealPath(string) error                   { return ErrUnsupported }
func defaultNativePlaySystemSound(SystemSound) error         { return ErrUnsupported }
func defaultNativeSendNotification(Notification) error       { return ErrUnsupported }
func defaultNativeStoreSecret(string, string, []byte) error  { return ErrSecretStoreUnavailable }
func defaultNativeLoadSecret(string, string) ([]byte, error) { return nil, ErrSecretStoreUnavailable }
func defaultNativeDeleteSecret(string, string) error         { return ErrSecretStoreUnavailable }

func defaultNativeEnableCrashDumps(string) (string, error) { return "", ErrUnsupported }

func defaultNativeShowFatalError(string, string) {}

func defaultNativeMonospaceFamilies() []string { return nil }
func defaultNativeFontFamilies() []string      { return nil }
func defaultNativeFontWeights(string) []int    { return nil }

func defaultNativeAppearance() Appearance { return AppearanceUnknown }

func defaultNativeWatchAppearance() {}

func defaultNativeSetAppearance(Appearance) {}

// nativeStartFileDrag is the Web-independent fallback: a target with neither a
// window the platform can drag from nor the Web's own drag has no way to take
// files out of one.
func defaultNativeStartFileDrag([]string, FileDragEffect) error {
	return ErrUnsupported
}

// defaultNativeStartFilePromiseDrag is the same fallback for promised content.
func defaultNativeStartFilePromiseDrag([]FilePromise) error {
	return ErrUnsupported
}
