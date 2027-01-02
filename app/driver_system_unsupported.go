//go:build !darwin && !windows && !linux && !(js && wasm)

package app

import "github.com/vivaui/viva/internal/platform"

func markNonNativeSystemUsed() {}

func driverClipboardText() (string, error, bool) { return "", nil, false }

func driverSetClipboardText(string) (error, bool) { return nil, false }

func driverSetClipboardTextWithSequence(string) (uint32, error, bool) { return 0, nil, false }

func driverSetClipboardTextIfSequence(string, uint32) (uint32, bool, error, bool) {
	return 0, false, nil, false
}

func driverSetSensitiveClipboardText(string) (func() (bool, error), error, bool) {
	return nil, nil, false
}

func driverSetRectangularClipboardText(string) (error, bool) { return nil, false }

func driverClipboardTextWithFormat() (string, bool, error, bool) { return "", false, nil, false }

func driverSetPrimarySelection(string) (error, bool) { return nil, false }

func driverPrimarySelection() (string, error, bool) { return "", nil, false }

func driverClipboardImage() (png []byte, err error, handled bool) { return nil, nil, false }

func driverClipboardFiles() (paths []string, err error, handled bool) { return nil, nil, false }

func driverSetClipboardFiles([]string) (error, bool) { return nil, false }

func driverSetClipboardImage([]byte) (error, bool) { return nil, false }

func driverSetClipboardImageWithSequence([]byte) (uint32, error, bool) { return 0, nil, false }

func driverSetClipboardImageIfSequence([]byte, uint32) (uint32, bool, error, bool) {
	return 0, false, nil, false
}

func driverStartFileDrag([]string, platform.DragEffect) (error, bool) {
	return nil, false
}

func driverStartFilePromiseDrag([]FilePromise) (error, bool) { return nil, false }

func driverClipboardHTML() (string, error, bool) { return "", nil, false }

func driverSetClipboardHTML(string, string) (error, bool) { return nil, false }

func driverSendNotification(Notification) (error, bool) { return nil, false }

func driverOpenURL(string) (error, bool)           { return nil, false }
func driverOpenPath(string) (error, bool)          { return nil, false }
func driverAddRecentDocument(string) (error, bool) { return nil, false }
func driverRevealPath(string) (error, bool)        { return nil, false }
func driverMoveToTrash(string) (bool, error)       { return false, nil }
func driverOpenWith(string, string) (error, bool) {
	return nil, false
}
func driverOpenInBrowser(string) (error, bool) { return nil, false }

func driverOpenFiles(OpenFileOptions) ([]string, error, bool) {
	return nil, nil, false
}

func driverOpenDirectories(OpenDirectoryOptions) ([]string, error, bool) {
	return nil, nil, false
}

func driverSaveFile(SaveFileOptions) (string, error, bool) {
	return "", nil, false
}

func driverSaveFileWithCheckbox(SaveFileOptions, SaveFileCheckbox) (SaveFileSelection, error, bool) {
	return SaveFileSelection{}, nil, false
}

func driverStoreSecret(string, string, []byte) (error, bool) { return nil, false }

func driverLoadSecret(string, string) ([]byte, error, bool)           { return nil, nil, false }
func driverLoadSecretIfUnlocked(string, string) ([]byte, error, bool) { return nil, nil, false }

func driverDeleteSecret(string, string) (error, bool) { return nil, false }

func driverPreventSleep(string) (func(), error, bool) { return nil, nil, false }

func driverStartElevated([]string) (bool, error) { return false, nil }
