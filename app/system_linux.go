//go:build linux && !android

package app

import (
	"errors"
	"fmt"
	"os"

	"github.com/vivaui/viva/gfx"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

// nativeReduceMotion is the desktop's preference for less animation: the settings portal,
// the XSETTINGS manager, or KDE's animation speed, whichever the desktop has.
func nativeReduceMotion() bool { return linuxplatform.ReduceMotion() }

// nativeTextEngine is the platform's text engine; nil keeps the reference metrics.
func nativeTextEngine() gfx.TextEngine { return linuxplatform.TextEngine() }

func nativePreferredLanguages() []string { return languagesFromEnvironment(os.Getenv) }

func nativeClipboardText() (string, error) {
	value, err := linuxplatform.ClipboardText()
	return value, linuxSystemError(err)
}

func nativeOnClipboardChange(notify func()) error {
	return linuxSystemError(linuxplatform.OnClipboardChange(notify))
}

func nativeSetClipboardText(value string) error {
	return linuxSystemError(linuxplatform.SetClipboardText(value))
}

func nativeSetClipboardTextWithSequence(value string) (uint32, error) {
	return 0, linuxSystemError(linuxplatform.SetClipboardText(value))
}

func nativeSetClipboardTextIfSequence(value string, _ uint32) (uint32, bool, error) {
	if err := linuxSystemError(linuxplatform.SetClipboardText(value)); err != nil {
		return 0, false, err
	}
	return 0, true, nil
}

func nativeHasClipboardImage() bool { return linuxplatform.HasClipboardImage() }

func nativeClipboardFiles() ([]string, error) {
	paths, err := linuxplatform.ClipboardFiles()
	return paths, linuxSystemError(err)
}

func nativeSetClipboardFiles(paths []string) error {
	return linuxSystemError(linuxplatform.SetClipboardFiles(paths))
}

// nativeSetClipboardFilePromises is absent: a file manager copies the paths the
// clipboard names, so a promise that has no path yet cannot be pasted.
func nativeSetClipboardFilePromises([]FilePromise, func()) error { return ErrUnsupported }

func nativeStartFileDrag(paths []string, allowed FileDragEffect) error {
	return linuxSystemError(linuxplatform.StartFileDrag(paths, allowed))
}

func nativeStartFilePromiseDrag(files []FilePromise) error {
	return linuxSystemError(linuxplatform.StartFilePromiseDrag(files))
}

func nativeClipboardImagePNG() ([]byte, error) {
	png, err := linuxplatform.ClipboardImagePNG()
	return png, linuxSystemError(err)
}

func nativeSetClipboardImage(png []byte) error {
	return linuxSystemError(linuxplatform.SetClipboardImage(png))
}

func nativeSetClipboardImageWithSequence(png []byte) (uint32, error) {
	return 0, linuxSystemError(linuxplatform.SetClipboardImage(png))
}

func nativeSetClipboardImageIfSequence(png []byte, _ uint32) (uint32, bool, error) {
	if err := linuxSystemError(linuxplatform.SetClipboardImage(png)); err != nil {
		return 0, false, err
	}
	return 0, true, nil
}

func nativeSetCursor(cursor Cursor) error {
	return linuxSystemError(linuxplatform.SetCursorShape(uint8(cursor)))
}

func nativeSetCursorImage(image *gfx.CursorImage) error {
	return linuxSystemError(linuxplatform.SetCursorImage(image))
}

func nativeOpenFiles(options OpenFileOptions) ([]string, error) {
	filters := make([]linuxplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = linuxplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	paths, canceled, err := linuxplatform.OpenFiles(linuxplatform.OpenFileOptions{
		Title: options.Title, InitialDirectory: options.InitialDirectory,
		Filters: filters, AllowMultiple: options.AllowMultiple,
	})
	if canceled {
		return nil, ErrCanceled
	}
	return paths, linuxSystemError(err)
}

func nativeOpenDirectories(options OpenDirectoryOptions, multiple bool) ([]string, error) {
	paths, canceled, err := linuxplatform.OpenDirectories(linuxplatform.OpenDirectoryOptions{Title: options.Title, InitialDirectory: options.InitialDirectory}, multiple)
	if canceled {
		return nil, ErrCanceled
	}
	return paths, linuxSystemError(err)
}

func nativeSaveFile(options SaveFileOptions) (string, error) {
	filters := make([]linuxplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = linuxplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	path, canceled, err := linuxplatform.SaveFile(linuxplatform.SaveFileOptions{
		Title: options.Title, SuggestedName: options.SuggestedName,
		DefaultExtension: options.DefaultExtension, Filters: filters,
	})
	if canceled {
		return "", ErrCanceled
	}
	return path, linuxSystemError(err)
}

func nativeSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
	filters := make([]linuxplatform.FileFilter, len(options.Filters))
	for index, filter := range options.Filters {
		filters[index] = linuxplatform.FileFilter{Name: filter.Name, Pattern: filter.Pattern}
	}
	path, checked, canceled, err := linuxplatform.SaveFileWithCheckbox(linuxplatform.SaveFileOptions{
		Title: options.Title, SuggestedName: options.SuggestedName,
		DefaultExtension: options.DefaultExtension, Filters: filters,
	}, checkbox.Label, checkbox.Checked)
	if canceled {
		return SaveFileSelection{}, ErrCanceled
	}
	if err != nil {
		return SaveFileSelection{}, linuxSystemError(err)
	}
	return SaveFileSelection{Path: path, Checked: checked}, nil
}

func nativeOpenURL(target string) error {
	return linuxSystemError(linuxplatform.OpenURL(target))
}

func nativeRevealPath(path string) error {
	return linuxSystemError(linuxplatform.RevealPath(path))
}

func nativeOpenWith(executable, path string) error {
	return linuxSystemError(linuxplatform.OpenWith(executable, path))
}

func nativeOpenInBrowser(path string) error {
	return linuxSystemError(linuxplatform.OpenInBrowser(path))
}

func nativePlaySystemSound(sound SystemSound) error {
	return linuxSystemError(linuxplatform.PlaySystemSound(uint8(sound)))
}

func nativeSendNotification(notification Notification) error {
	return linuxSystemError(linuxplatform.SendNotification(notification.Title, notification.Body))
}

func linuxSystemError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, linuxplatform.ErrUnsupported) {
		return fmt.Errorf("%w: %s", ErrUnsupported, err)
	}
	return err
}

func nativeStoreSecret(service, account string, secret []byte) error {
	return secretError(linuxplatform.StoreSecret(service, account, secret))
}

func nativeLoadSecret(service, account string) ([]byte, error) {
	secret, err := linuxplatform.LoadSecret(service, account)
	return secret, secretError(err)
}

func nativeLoadSecretIfUnlocked(service, account string) ([]byte, error) {
	secret, err := linuxplatform.LoadSecretIfUnlocked(service, account)
	return secret, secretError(err)
}

func nativeDeleteSecret(service, account string) error {
	return secretError(linuxplatform.DeleteSecret(service, account))
}

func nativeEnableCrashDumps(string) (string, error) { return "", ErrUnsupported }

func nativeShowFatalError(title, message string) { linuxplatform.ShowFatalError(title, message) }

func nativeMonospaceFamilies() []string { return linuxplatform.MonospaceFamilies() }
func nativeFontFamilies() []string      { return linuxplatform.FontFamilies() }
func nativeFontFamilyInfos() []FontFamilyInfo {
	return convertFontFamilyInfos(linuxplatform.FontFamilyInfos())
}

func nativeFontWeights(family string) []int { return linuxplatform.FontWeights(family) }
func nativeMonoFaceWeights(face gfx.MonoFace) []int {
	return linuxplatform.MonoFaceWeights(face)
}

func nativeAppearance() Appearance { return appearanceOf(linuxplatform.DarkAppearance()) }

func nativeWatchAppearance() {} // the event loop listens while an observer is set (platform.DesktopWatched)

func nativeSetAppearance(Appearance) {} // Viva draws the window buttons

func nativeMoveToTrash(path string) (string, error) {
	trashed, err := linuxplatform.MoveToTrash(path)
	return trashed, linuxSystemError(err)
}

func nativeClipboardSequence() uint32 { return 0 }
