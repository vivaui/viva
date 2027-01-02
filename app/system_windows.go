//go:build windows

package app

import (
	"github.com/vivaui/viva/gfx"
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func nativeLocalFolderShortcut(path string) (string, bool) {
	return windowsplatform.LocalFolderShortcut(path)
}

func nativeClipboardText() (string, error) { return windowsplatform.ClipboardText() }

func nativeHasClipboardImage() bool { return windowsplatform.HasClipboardImage() }

func nativeClipboardImagePNG() ([]byte, error) { return windowsplatform.ClipboardImagePNG() }

func nativeSetClipboardImage(png []byte) error { return windowsplatform.SetClipboardImage(png) }

func nativeSetClipboardImageWithSequence(png []byte) (uint32, error) {
	return windowsplatform.SetClipboardImageWithSequence(png)
}

func nativeSetClipboardImageIfSequence(png []byte, expected uint32) (uint32, bool, error) {
	return windowsplatform.SetClipboardImageIfSequence(png, expected)
}

func nativeClipboardFiles() ([]string, error) { return windowsplatform.ClipboardFiles() }

func nativeSetClipboardFiles(paths []string) error { return windowsplatform.SetClipboardFiles(paths) }

func nativeSetClipboardFilePromises(files []FilePromise, released func()) error {
	return windowsplatform.SetClipboardFilePromises(files, released)
}

func nativeStartFileDrag(paths []string, allowed FileDragEffect) error {
	return windowsplatform.StartFileDrag(paths, allowed)
}

func nativeStartFilePromiseDrag(files []FilePromise) error {
	return windowsplatform.StartFilePromiseDrag(files)
}

func nativeReduceMotion() bool { return windowsplatform.ReduceMotion() }

// nativeTextEngine is the platform's text engine; nil keeps the reference metrics.
func nativeTextEngine() gfx.TextEngine { return windowsplatform.TextEngine() }

func nativePreferredLanguages() []string { return windowsplatform.PreferredLanguages() }

func nativeSetClipboardText(value string) error {
	return windowsplatform.SetClipboardText(value)
}

func nativeSetClipboardTextWithSequence(value string) (uint32, error) {
	return windowsplatform.SetClipboardTextWithSequence(value)
}

func nativeSetClipboardTextIfSequence(value string, expected uint32) (uint32, bool, error) {
	return windowsplatform.SetClipboardTextIfSequence(value, expected)
}

func nativeOnClipboardChange(notify func()) error {
	return windowsplatform.OnClipboardChange(notify)
}
func nativeSetCursor(cursor Cursor) error {
	return windowsplatform.SetCursorShape(uint8(cursor))
}
func nativeOpenFiles(options OpenFileOptions) ([]string, error) {
	filters := make([]windowsplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = windowsplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	paths, canceled, err := windowsplatform.OpenFiles(windowsplatform.OpenFileOptions{
		Title: options.Title, InitialDirectory: options.InitialDirectory,
		Filters: filters, AllowMultiple: options.AllowMultiple,
	})
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}

func nativeOpenDirectories(options OpenDirectoryOptions, multiple bool) ([]string, error) {
	paths, canceled, err := windowsplatform.OpenDirectories(windowsplatform.OpenDirectoryOptions{Title: options.Title, InitialDirectory: options.InitialDirectory}, multiple)
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}
func windowsSaveFileOptions(options SaveFileOptions) windowsplatform.SaveFileOptions {
	filters := make([]windowsplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = windowsplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	return windowsplatform.SaveFileOptions{
		Title: options.Title, SuggestedName: options.SuggestedName,
		DefaultExtension: options.DefaultExtension, Filters: filters,
		ApplicationHandlesOverwrite: options.ApplicationHandlesOverwrite,
	}
}

func nativeSaveFile(options SaveFileOptions) (string, error) {
	path, canceled, err := windowsplatform.SaveFile(windowsSaveFileOptions(options))
	if canceled {
		return "", ErrCanceled
	}
	return path, err
}

func nativeSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
	path, checked, canceled, err := windowsplatform.SaveFileWithCheckbox(windowsSaveFileOptions(options), checkbox.Label, checkbox.Checked)
	if canceled {
		return SaveFileSelection{}, ErrCanceled
	}
	if err != nil {
		return SaveFileSelection{}, err
	}
	return SaveFileSelection{Path: path, Checked: checked}, nil
}
func nativeOpenURL(target string) error { return windowsplatform.OpenURL(target) }

func nativeRevealPath(path string) error { return windowsplatform.RevealPath(path) }

func nativeOpenWith(executable, path string) error {
	return windowsplatform.OpenWith(executable, path)
}

func nativeOpenInBrowser(path string) error { return windowsplatform.OpenInBrowser(path) }
func nativePlaySystemSound(sound SystemSound) error {
	return windowsplatform.PlaySystemSound(uint8(sound))
}
func nativeSendNotification(notification Notification) error {
	return windowsplatform.SendNotification(notification.Title, notification.Body)
}

func nativeStoreSecret(service, account string, secret []byte) error {
	return secretError(windowsplatform.StoreSecret(service, account, secret))
}

func nativeLoadSecret(service, account string) ([]byte, error) {
	secret, err := windowsplatform.LoadSecret(service, account)
	return secret, secretError(err)
}

func nativeLoadSecretIfUnlocked(service, account string) ([]byte, error) {
	secret, err := windowsplatform.LoadSecretIfUnlocked(service, account)
	return secret, secretError(err)
}

func nativeDeleteSecret(service, account string) error {
	return secretError(windowsplatform.DeleteSecret(service, account))
}

func nativeEnableCrashDumps(relativeDir string) (string, error) {
	return windowsplatform.EnableCrashDumps(relativeDir)
}

func nativeShowFatalError(title, message string) { windowsplatform.ShowFatalError(title, message) }

func nativeMonospaceFamilies() []string { return windowsplatform.MonospaceFamilies() }
func nativeFontFamilies() []string      { return windowsplatform.FontFamilies() }
func nativeFontFamilyInfos() []FontFamilyInfo {
	return convertFontFamilyInfos(windowsplatform.FontFamilyInfos())
}
func nativeFontWeights(family string) []int { return windowsplatform.FontWeights(family) }
func nativeMonoFaceWeights(face gfx.MonoFace) []int {
	return windowsplatform.MonoFaceWeights(face)
}

func nativeAppearance() Appearance { return appearanceOf(windowsplatform.DarkAppearance()) }

func nativeWatchAppearance() {} // the window procedure hears the settings change

func nativeSetAppearance(appearance Appearance) {
	windowsplatform.SetAppearance(appearance == AppearanceLight, appearance == AppearanceDark)
}

func nativeSetCursorImage(image *gfx.CursorImage) error {
	return windowsplatform.SetCursorImage(image)
}

func nativeMoveToTrash(path string) (string, error) { return "", windowsplatform.MoveToTrash(path) }

func nativeClipboardSequence() uint32 { return windowsplatform.ClipboardSequence() }
