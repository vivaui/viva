package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/hostbridge"
	"github.com/vivaui/viva/internal/platform"
)

func externallyDriven() bool {
	b := hostbridge.Selected()
	return b != nil && b.ExternallyDriven
}

// A host without a cursor service still renders and routes pointer events.
// The public SetCursor API keeps reporting the missing capability to callers.
func optionalNativeCursor(cursor Cursor) error {
	err := nativeSetCursor(cursor)
	if errors.Is(err, ErrUnsupported) {
		return nil
	}
	return err
}

func checkNativeApplicationThread() error {
	if hostbridge.Selected() != nil {
		return nil
	}
	return defaultCheckNativeApplicationThread()
}

func watchDesktopSettings(c *gfx.Canvas, w *platform.Waker) func() {
	if b := hostbridge.Selected(); b != nil {
		if watch := b.Services().WatchSettings; watch != nil {
			stop := watch(func(changed platform.DesktopSetting) {
				if changed&platform.SettingMotion != 0 {
					c.SetReduceMotion(nativeReduceMotion())
				}
				if changed&platform.SettingFonts != 0 {
					c.SetTextEngine(nativeTextEngine())
				}
				if w != nil {
					w.Wake()
				}
			})
			if stop != nil {
				return stop
			}
		}
		return func() {}
	}
	return defaultWatchDesktopSettings(c, w)
}

func toBridgeFilters(filters []FileFilter) []hostbridge.FileFilter {
	if len(filters) == 0 {
		return nil
	}
	out := make([]hostbridge.FileFilter, len(filters))
	for i, f := range filters {
		out[i] = hostbridge.FileFilter{Name: f.Name, Pattern: f.Pattern}
	}
	return out
}

func backendSetAutostart(entry Autostart, enabled bool) (bool, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetAutostart; f != nil {
			return true, f(hostbridge.Autostart{ID: entry.ID, Name: entry.Name, Args: entry.Args}, enabled)
		}
		return true, ErrUnsupported
	}
	return false, nil
}

func backendAutostartEnabled(id string) (bool, bool, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().AutostartEnabled; f != nil {
			enabled, err := f(id)
			return enabled, true, err
		}
		return false, true, ErrUnsupported
	}
	return false, false, nil
}

func nativePreventSleep(reason string) (func(), error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().PreventSleep; f != nil {
			return f(reason)
		}
		return nil, ErrSleepPreventionUnavailable
	}
	return defaultNativePreventSleep(reason)
}

func nativeReduceMotion() bool {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ReduceMotion; f != nil {
			return f()
		}
		return false
	}
	return defaultNativeReduceMotion()
}

func nativeTextEngine() gfx.TextEngine {
	if b := hostbridge.Selected(); b != nil {
		return b.TextEngine()
	}
	return defaultNativeTextEngine()
}

func nativePreferredLanguages() []string {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().PreferredLanguages; f != nil {
			return f()
		}
		return nil
	}
	return defaultNativePreferredLanguages()
}

func nativeClipboardText() (string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ClipboardText; f != nil {
			return f()
		}
		return "", ErrUnsupported
	}
	return defaultNativeClipboardText()
}

func nativeSetClipboardText(value string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetClipboardText; f != nil {
			return f(value)
		}
		return ErrUnsupported
	}
	return defaultNativeSetClipboardText(value)
}

func nativeHasClipboardImage() bool {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().HasClipboardImage; f != nil {
			return f()
		}
		return false
	}
	return defaultNativeHasClipboardImage()
}

func nativeClipboardImagePNG() ([]byte, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ClipboardImagePNG; f != nil {
			return f()
		}
		return nil, ErrUnsupported
	}
	return defaultNativeClipboardImagePNG()
}

func nativeSetClipboardImage(png []byte) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetClipboardImage; f != nil {
			return f(png)
		}
		return ErrUnsupported
	}
	return defaultNativeSetClipboardImage(png)
}

func nativeSetClipboardFilePromises(files []FilePromise, released func()) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetClipboardFilePromises; f != nil {
			return f(files, released)
		}
		return ErrUnsupported
	}
	return defaultNativeSetClipboardFilePromises(files, released)
}

func nativeSetSensitiveClipboardText(value string) (func() (bool, error), error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetSensitiveClipboardText; f != nil {
			return f(value)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeSetSensitiveClipboardText(value)
}

func nativeSetRectangularClipboardText(value string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetRectangularClipboardText; f != nil {
			return f(value)
		}
		return nativeSetClipboardText(value)
	}
	return defaultNativeSetRectangularClipboardText(value)
}

func nativeClipboardTextWithFormat() (string, bool, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ClipboardTextWithFormat; f != nil {
			return f()
		}
		value, err := nativeClipboardText()
		return value, false, err
	}
	return defaultNativeClipboardTextWithFormat()
}

func nativeStartFileDrag(paths []string, allowed FileDragEffect) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().StartFileDrag; f != nil {
			return f(paths, allowed)
		}
		return ErrUnsupported
	}
	return defaultNativeStartFileDrag(paths, allowed)
}

func nativeStartFilePromiseDrag(files []FilePromise) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().StartFilePromiseDrag; f != nil {
			return f(files)
		}
		return ErrUnsupported
	}
	return defaultNativeStartFilePromiseDrag(files)
}

func nativeOnClipboardChange(notify func()) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OnClipboardChange; f != nil {
			return f(notify)
		}
		return ErrUnsupported
	}
	return defaultNativeOnClipboardChange(notify)
}

func nativeSetCursor(cursor Cursor) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetCursor; f != nil {
			return f(uint8(cursor))
		}
		return ErrUnsupported
	}
	return defaultNativeSetCursor(cursor)
}

func nativeSetCursorImage(image *gfx.CursorImage) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetCursorImage; f != nil {
			return f(image)
		}
		return ErrUnsupported
	}
	return defaultNativeSetCursorImage(image)
}

func nativeOpenFiles(options OpenFileOptions) ([]string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OpenFiles; f != nil {
			return f(hostbridge.OpenFileOptions{
				Title:           options.Title,
				Filters:         toBridgeFilters(options.Filters),
				AllowMultiple:   options.AllowMultiple,
				ShowHiddenFiles: options.ShowHiddenFiles,
			})
		}
		return nil, ErrUnsupported
	}
	return defaultNativeOpenFiles(options)
}

func nativeOpenDirectories(options OpenDirectoryOptions, multiple bool) ([]string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OpenDirectories; f != nil {
			return f(hostbridge.OpenDirectoryOptions{
				Title:            options.Title,
				InitialDirectory: options.InitialDirectory,
				ShowHiddenFiles:  options.ShowHiddenFiles,
			}, multiple)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeOpenDirectories(options, multiple)
}

func nativeSaveFile(options SaveFileOptions) (string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SaveFile; f != nil {
			return f(hostbridge.SaveFileOptions{
				Title:            options.Title,
				SuggestedName:    options.SuggestedName,
				DefaultExtension: options.DefaultExtension,
				Filters:          toBridgeFilters(options.Filters),
			})
		}
		return "", ErrUnsupported
	}
	return defaultNativeSaveFile(options)
}

func nativeOpenURL(target string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OpenURL; f != nil {
			return f(target)
		}
		return ErrUnsupported
	}
	return defaultNativeOpenURL(target)
}

func nativeOpenWith(executable, path string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OpenWith; f != nil {
			return f(executable, path)
		}
		return ErrUnsupported
	}
	return defaultNativeOpenWith(executable, path)
}

func nativeOpenInBrowser(path string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().OpenInBrowser; f != nil {
			return f(path)
		}
		return fmt.Errorf("%w: OpenPathInBrowser", ErrUnsupported)
	}
	return defaultNativeOpenInBrowser(path)
}

func nativePlaySystemSound(sound SystemSound) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().PlaySystemSound; f != nil {
			return f(uint8(sound))
		}
		return ErrUnsupported
	}
	return defaultNativePlaySystemSound(sound)
}

func nativeSendNotification(notification Notification) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SendNotification; f != nil {
			return f(hostbridge.Notification{Title: notification.Title, Body: notification.Body})
		}
		return ErrUnsupported
	}
	return defaultNativeSendNotification(notification)
}

func nativeShowNotification(notification Notification, events NotificationEvents) (func(), error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ShowNotification; f != nil {
			return f(
				hostbridge.Notification{Title: notification.Title, Body: notification.Body},
				hostbridge.NotificationEvents{OnActivate: events.OnActivate, OnError: events.OnError},
			)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeShowNotification(notification, events)
}

func nativeStoreSecret(service, account string, secret []byte) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().StoreSecret; f != nil {
			return f(service, account, secret)
		}
		return ErrSecretStoreUnavailable
	}
	return defaultNativeStoreSecret(service, account, secret)
}

func nativeLoadSecret(service, account string) ([]byte, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().LoadSecret; f != nil {
			return f(service, account)
		}
		return nil, ErrSecretStoreUnavailable
	}
	return defaultNativeLoadSecret(service, account)
}

func nativeDeleteSecret(service, account string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().DeleteSecret; f != nil {
			return f(service, account)
		}
		return ErrSecretStoreUnavailable
	}
	return defaultNativeDeleteSecret(service, account)
}

func nativeEnableCrashDumps(directory string) (string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().EnableCrashDumps; f != nil {
			return f(directory)
		}
		return "", ErrUnsupported
	}
	return defaultNativeEnableCrashDumps(directory)
}

func nativeShowFatalError(title, message string) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ShowFatalError; f != nil {
			f(title, message)
		}
		return
	}
	defaultNativeShowFatalError(title, message)
}

func nativeMonospaceFamilies() []string {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().MonospaceFamilies; f != nil {
			return f()
		}
		return nil
	}
	return defaultNativeMonospaceFamilies()
}

func nativeFontFamilies() []string {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().FontFamilies; f != nil {
			return f()
		}
		return nil
	}
	return defaultNativeFontFamilies()
}

func nativeFontWeights(family string) []int {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().FontWeights; f != nil {
			return f(family)
		}
		return nil
	}
	return defaultNativeFontWeights(family)
}

func nativeAppearance() Appearance {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().Appearance; f != nil {
			return Appearance(f())
		}
		return AppearanceUnknown
	}
	return defaultNativeAppearance()
}

func nativeWatchAppearance() {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().WatchAppearance; f != nil {
			f()
		}
		return
	}
	defaultNativeWatchAppearance()
}

func nativeSetAppearance(appearance Appearance) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetAppearance; f != nil {
			f(uint8(appearance))
		}
		return
	}
	defaultNativeSetAppearance(appearance)
}

func nativeSetPrimarySelection(value string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetPrimarySelection; f != nil {
			return f(value)
		}
		return ErrUnsupported
	}
	return defaultNativeSetPrimarySelection(value)
}

func nativePrimarySelection() (string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().PrimarySelection; f != nil {
			return f()
		}
		return "", ErrUnsupported
	}
	return defaultNativePrimarySelection()
}

func nativeSchemeHandlerAvailable(scheme string) (bool, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SchemeHandlerAvailable; f != nil {
			return f(scheme)
		}
		return false, ErrUnsupported
	}
	return defaultNativeSchemeHandlerAvailable(scheme)
}

func nativeFileIcon(path string, pixels int) ([]byte, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().FileIcon; f != nil {
			return f(path, pixels)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeFileIcon(path, pixels)
}

func nativeHighContrast() bool {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().HighContrast; f != nil {
			return f()
		}
		return false
	}
	return defaultNativeHighContrast()
}

func nativeTextMenus() bool {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().TextMenus; f != nil {
			return f()
		}
		return false
	}
	return defaultNativeTextMenus()
}

func nativeElevated() bool {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().Elevated; f != nil {
			return f()
		}
		return false
	}
	return defaultNativeElevated()
}

func nativeStartElevated(executable string, args []string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().StartElevated; f != nil {
			return f(executable, args)
		}
		return fmt.Errorf("%w: elevated start", ErrUnsupported)
	}
	return defaultNativeStartElevated(executable, args)
}

func runNative(c platform.Config) error {
	if b := hostbridge.Selected(); b != nil {
		return b.Run(c)
	}
	return defaultRunNative(c)
}

func runNativeApplication(start platform.ApplicationStart) error {
	if b := hostbridge.Selected(); b != nil {
		return b.RunApplication(start)
	}
	return defaultRunNativeApplication(start)
}

func nativeRequestClipboardImage(done func([]byte, error)) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().RequestClipboardImage; f != nil {
			f(done)
			return
		}
		png, err := nativeClipboardImagePNG()
		done(png, err)
		return
	}
	defaultNativeRequestClipboardImage(done)
}

func nativeClipboardFiles() ([]string, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ClipboardFiles; f != nil {
			return f()
		}
		return nil, ErrUnsupported
	}
	return defaultNativeClipboardFiles()
}

func nativeSetClipboardFiles(paths []string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetClipboardFiles; f != nil {
			return f(paths)
		}
		return ErrUnsupported
	}
	return defaultNativeSetClipboardFiles(paths)
}

func nativeSetClipboardHTML(html, alt string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SetClipboardHTML; f != nil {
			return f(html, alt)
		}
		return ErrUnsupported
	}
	return defaultNativeSetClipboardHTML(html, alt)
}

func nativeSaveFileWithCheckbox(options SaveFileOptions, checkbox SaveFileCheckbox) (SaveFileSelection, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().SaveFileWithCheckbox; f != nil {
			sel, err := f(hostbridge.SaveFileOptions{
				Title:            options.Title,
				SuggestedName:    options.SuggestedName,
				DefaultExtension: options.DefaultExtension,
				Filters:          toBridgeFilters(options.Filters),
			}, hostbridge.SaveFileCheckbox{Label: checkbox.Label, Checked: checkbox.Checked})
			return SaveFileSelection{Path: sel.Path, Checked: sel.Checked}, err
		}
		return SaveFileSelection{}, ErrUnsupported
	}
	return defaultNativeSaveFileWithCheckbox(options, checkbox)
}

func nativeRevealPath(path string) error {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().RevealPath; f != nil {
			return f(path)
		}
		return ErrUnsupported
	}
	return defaultNativeRevealPath(path)
}

func nativeRegisterGlobalShortcut(s GlobalShortcut, pressed func()) (func(), error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().RegisterGlobalShortcut; f != nil {
			return f(hostbridge.GlobalShortcut{Key: s.Key, Modifiers: s.Modifiers}, pressed)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeRegisterGlobalShortcut(s, pressed)
}

func nativeLockKeys() gfx.LockKeys {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().LockKeys; f != nil {
			return f()
		}
		return gfx.LockKeys{}
	}
	return defaultNativeLockKeys()
}

func nativeProtectUserData(data []byte) ([]byte, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().ProtectUserData; f != nil {
			return f(data)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeProtectUserData(data)
}

func nativeUnprotectUserData(sealed []byte) ([]byte, error) {
	if b := hostbridge.Selected(); b != nil {
		if f := b.Services().UnprotectUserData; f != nil {
			return f(sealed)
		}
		return nil, ErrUnsupported
	}
	return defaultNativeUnprotectUserData(sealed)
}
