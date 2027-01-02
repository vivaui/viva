//go:build darwin && !ios

package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/gfx"
	darwinplatform "github.com/vivaui/viva/internal/platform/darwin"
)

func nativeClipboardText() (string, error) { return darwinplatform.ClipboardText() }

func nativeHasClipboardImage() bool { return darwinplatform.HasClipboardImage() }

func nativeClipboardImagePNG() ([]byte, error) { return darwinplatform.ClipboardImagePNG() }

func nativeSetClipboardImage(png []byte) error { return darwinplatform.SetClipboardImage(png) }

func nativeSetClipboardImageWithSequence(png []byte) (uint32, error) {
	return darwinplatform.SetClipboardImageWithSequence(png)
}

func nativeSetClipboardImageIfSequence(png []byte, expected uint32) (uint32, bool, error) {
	return darwinplatform.SetClipboardImageIfSequence(png, expected)
}

func nativeClipboardFiles() ([]string, error) { return darwinplatform.ClipboardFiles() }

func nativeSetClipboardFiles(paths []string) error { return darwinplatform.SetClipboardFiles(paths) }

// nativeSetClipboardFilePromises is absent: Finder copies the files a
// pasteboard names by path, so a promise that has no path yet cannot be pasted.
func nativeSetClipboardFilePromises([]FilePromise, func()) error { return ErrUnsupported }

func nativeStartFileDrag(paths []string, allowed FileDragEffect) error {
	return darwinplatform.StartFileDrag(paths, allowed)
}

func nativeStartFilePromiseDrag(files []FilePromise) error {
	return darwinplatform.StartFilePromiseDrag(files)
}

func nativeReduceMotion() bool { return darwinplatform.ReduceMotion() }

// nativeTextEngine is the platform's text engine; nil keeps the reference metrics.
func nativeTextEngine() gfx.TextEngine { return darwinplatform.SharedTextEngine() }

func nativePreferredLanguages() []string { return darwinplatform.PreferredLanguages() }

func nativeOnClipboardChange(notify func()) error {
	return darwinplatform.OnClipboardChange(notify)
}

func nativeSetClipboardText(value string) error {
	return darwinplatform.SetClipboardText(value)
}

func nativeSetClipboardTextWithSequence(value string) (uint32, error) {
	return darwinplatform.SetClipboardTextWithSequence(value)
}

func nativeSetClipboardTextIfSequence(value string, expected uint32) (uint32, bool, error) {
	return darwinplatform.SetClipboardTextIfSequence(value, expected)
}

func nativeSetCursor(cursor Cursor) error {
	return darwinplatform.SetCursorShape(uint8(cursor))
}

func nativeSetCursorImage(image *gfx.CursorImage) error {
	return darwinplatform.SetCursorImage(image)
}

func nativeOpenFiles(options OpenFileOptions) ([]string, error) {
	filters := make([]darwinplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = darwinplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	paths, canceled, err := darwinplatform.OpenFiles(darwinplatform.OpenFileOptions{
		Title: options.Title, InitialDirectory: options.InitialDirectory,
		Filters: filters, AllowMultiple: options.AllowMultiple,
		ShowHiddenFiles: options.ShowHiddenFiles,
	})
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}

func nativeOpenDirectories(options OpenDirectoryOptions, multiple bool) ([]string, error) {
	paths, canceled, err := darwinplatform.OpenDirectories(darwinplatform.OpenDirectoryOptions{
		Title: options.Title, InitialDirectory: options.InitialDirectory,
		ShowHiddenFiles: options.ShowHiddenFiles,
	}, multiple)
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}

func nativeSaveFile(options SaveFileOptions) (string, error) {
	filters := make([]darwinplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = darwinplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	path, canceled, err := darwinplatform.SaveFile(darwinplatform.SaveFileOptions{
		Title: options.Title, SuggestedName: options.SuggestedName,
		DefaultExtension: options.DefaultExtension, Filters: filters,
	})
	if canceled {
		return "", ErrCanceled
	}
	return path, err
}

func nativeSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
	filters := make([]darwinplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = darwinplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	path, checked, canceled, err := darwinplatform.SaveFileWithCheckbox(darwinplatform.SaveFileOptions{
		Title: options.Title, SuggestedName: options.SuggestedName,
		DefaultExtension: options.DefaultExtension, Filters: filters,
	}, checkbox.Label, checkbox.Checked)
	if canceled {
		return SaveFileSelection{}, ErrCanceled
	}
	if err != nil {
		return SaveFileSelection{}, err
	}
	return SaveFileSelection{Path: path, Checked: checked}, nil
}

func nativeOpenURL(target string) error { return darwinplatform.OpenURL(target) }

func nativeRevealPath(path string) error { return darwinplatform.RevealPath(path) }

func nativeOpenWith(executable, path string) error {
	return darwinplatform.OpenWith(executable, path)
}

func nativeOpenInBrowser(path string) error { return darwinplatform.OpenInBrowser(path) }

func nativePlaySystemSound(sound SystemSound) error {
	return darwinplatform.PlaySystemSound(uint8(sound))
}

func nativeSendNotification(notification Notification) error {
	return darwinNotificationError(darwinplatform.SendNotification(notification.Title, notification.Body))
}

func darwinNotificationError(err error) error {
	if errors.Is(err, darwinplatform.ErrPermissionDenied) {
		return fmt.Errorf("send notification: %w", ErrPermissionDenied)
	}
	return err
}

func nativeStoreSecret(service, account string, secret []byte) error {
	return secretError(darwinplatform.StoreSecret(service, account, secret))
}

func nativeLoadSecret(service, account string) ([]byte, error) {
	secret, err := darwinplatform.LoadSecret(service, account)
	return secret, secretError(err)
}

func nativeLoadSecretIfUnlocked(service, account string) ([]byte, error) {
	secret, err := darwinplatform.LoadSecretIfUnlocked(service, account)
	return secret, secretError(err)
}

func nativeDeleteSecret(service, account string) error {
	return secretError(darwinplatform.DeleteSecret(service, account))
}

func nativeEnableCrashDumps(string) (string, error) { return "", ErrUnsupported }

func nativeShowFatalError(title, message string) { darwinplatform.ShowFatalError(title, message) }

func nativeMonospaceFamilies() []string { return darwinplatform.MonospaceFamilies() }
func nativeFontFamilies() []string      { return darwinplatform.FontFamilies() }
func nativeFontFamilyInfos() []FontFamilyInfo {
	return convertFontFamilyInfos(darwinplatform.FontFamilyInfos())
}

func nativeFontWeights(family string) []int { return darwinplatform.FontWeights(family) }
func nativeMonoFaceWeights(face gfx.MonoFace) []int {
	return darwinplatform.MonoFaceWeights(face)
}

func nativeAppearance() Appearance {
	if darwinplatform.DarkAppearance() {
		return AppearanceDark
	}
	return AppearanceLight
}

func nativeWatchAppearance() { darwinplatform.WatchAppearance() }

func nativeSetAppearance(appearance Appearance) {
	darwinplatform.SetAppearance(appearance == AppearanceLight, appearance == AppearanceDark)
}

func nativeMoveToTrash(path string) (string, error) {
	trashed, err := darwinplatform.MoveToTrash(path)
	if errors.Is(err, darwinplatform.ErrNoTrash) {
		return "", fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	return trashed, err
}

func nativeClipboardSequence() uint32 { return darwinplatform.ClipboardSequence() }
