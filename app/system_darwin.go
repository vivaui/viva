//go:build !viva_host && darwin && !ios

package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/gfx"
	darwinplatform "github.com/vivaui/viva/internal/platform/darwin"
)

func defaultNativeClipboardText() (string, error) { return darwinplatform.ClipboardText() }

func defaultNativeHasClipboardImage() bool { return darwinplatform.HasClipboardImage() }

func defaultNativeClipboardImagePNG() ([]byte, error) { return darwinplatform.ClipboardImagePNG() }

func defaultNativeSetClipboardImage(png []byte) error { return darwinplatform.SetClipboardImage(png) }

func defaultNativeClipboardFiles() ([]string, error) { return darwinplatform.ClipboardFiles() }

func defaultNativeSetClipboardFiles(paths []string) error {
	return darwinplatform.SetClipboardFiles(paths)
}

// defaultNativeSetClipboardFilePromises is absent: Finder copies the files a
// pasteboard names by path, so a promise that has no path yet cannot be pasted.
func defaultNativeSetClipboardFilePromises([]FilePromise, func()) error { return ErrUnsupported }

func defaultNativeStartFileDrag(paths []string, allowed FileDragEffect) error {
	return darwinplatform.StartFileDrag(paths, allowed)
}

func defaultNativeStartFilePromiseDrag(files []FilePromise) error {
	return darwinplatform.StartFilePromiseDrag(files)
}

func defaultNativeReduceMotion() bool { return darwinplatform.ReduceMotion() }

// nativeTextEngine is the platform's text engine; nil keeps the reference metrics.
func defaultNativeTextEngine() gfx.TextEngine { return darwinplatform.SharedTextEngine() }

func defaultNativePreferredLanguages() []string { return darwinplatform.PreferredLanguages() }

func defaultNativeOnClipboardChange(notify func()) error {
	return darwinplatform.OnClipboardChange(notify)
}

func defaultNativeSetClipboardText(value string) error {
	return darwinplatform.SetClipboardText(value)
}

func defaultNativeSetCursor(cursor Cursor) error {
	return darwinplatform.SetCursorShape(uint8(cursor))
}

func defaultNativeSetCursorImage(image *gfx.CursorImage) error {
	return darwinplatform.SetCursorImage(image)
}

func defaultNativeOpenFiles(options OpenFileOptions) ([]string, error) {
	filters := make([]darwinplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = darwinplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	paths, canceled, err := darwinplatform.OpenFiles(darwinplatform.OpenFileOptions{
		Title: options.Title, Filters: filters, AllowMultiple: options.AllowMultiple,
		ShowHiddenFiles: options.ShowHiddenFiles,
	})
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}

func defaultNativeOpenDirectories(options OpenDirectoryOptions, multiple bool) ([]string, error) {
	paths, canceled, err := darwinplatform.OpenDirectories(darwinplatform.OpenDirectoryOptions{
		Title: options.Title, InitialDirectory: options.InitialDirectory,
		ShowHiddenFiles: options.ShowHiddenFiles,
	}, multiple)
	if canceled {
		return nil, ErrCanceled
	}
	return paths, err
}

func defaultNativeSaveFile(options SaveFileOptions) (string, error) {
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

func defaultNativeSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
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

func defaultNativeOpenURL(target string) error { return darwinplatform.OpenURL(target) }

func defaultNativeRevealPath(path string) error { return darwinplatform.RevealPath(path) }

func defaultNativeOpenWith(executable, path string) error {
	return darwinplatform.OpenWith(executable, path)
}

func defaultNativeOpenInBrowser(path string) error { return darwinplatform.OpenInBrowser(path) }

func defaultNativePlaySystemSound(sound SystemSound) error {
	return darwinplatform.PlaySystemSound(uint8(sound))
}

func defaultNativeSendNotification(notification Notification) error {
	return darwinNotificationError(darwinplatform.SendNotification(notification.Title, notification.Body))
}

func darwinNotificationError(err error) error {
	if errors.Is(err, darwinplatform.ErrPermissionDenied) {
		return fmt.Errorf("send notification: %w", ErrPermissionDenied)
	}
	return err
}

func defaultNativeStoreSecret(service, account string, secret []byte) error {
	return secretError(darwinplatform.StoreSecret(service, account, secret))
}

func defaultNativeLoadSecret(service, account string) ([]byte, error) {
	secret, err := darwinplatform.LoadSecret(service, account)
	return secret, secretError(err)
}

func defaultNativeDeleteSecret(service, account string) error {
	return secretError(darwinplatform.DeleteSecret(service, account))
}

func defaultNativeEnableCrashDumps(string) (string, error) { return "", ErrUnsupported }

func defaultNativeShowFatalError(title, message string) {
	darwinplatform.ShowFatalError(title, message)
}

func defaultNativeMonospaceFamilies() []string { return darwinplatform.MonospaceFamilies() }
func defaultNativeFontFamilies() []string      { return darwinplatform.FontFamilies() }

// nativeFontWeights is empty: the darwin engine follows a family but not the weights
// it is drawn at.
func defaultNativeFontWeights(string) []int { return nil }

func defaultNativeAppearance() Appearance {
	if darwinplatform.DarkAppearance() {
		return AppearanceDark
	}
	return AppearanceLight
}

func defaultNativeWatchAppearance() { darwinplatform.WatchAppearance() }

func defaultNativeSetAppearance(appearance Appearance) {
	darwinplatform.SetAppearance(appearance == AppearanceLight, appearance == AppearanceDark)
}
