package app

// Capability names a platform integration an application may use. Capabilities
// are static for a build target; a runtime permission may still refuse an
// individual call.
type Capability uint64

const (
	CapabilityMultiWindow Capability = 1 << iota
	CapabilityStatusItem
	CapabilityFileDrop
	CapabilityClipboardText
	CapabilityClipboardTextAsync
	CapabilityClipboardImage
	CapabilityClipboardImageAsync
	CapabilityClipboardFiles
	CapabilityClipboardHTML
	CapabilityFileDialogs
	CapabilityFileDialogsAsync
	CapabilityDirectoryDialogs
	CapabilitySecretStore
	CapabilityNotifications
	CapabilityNotificationPermission
	CapabilitySystemSound
	CapabilityFontEnumeration
	CapabilityFontRegistration
	CapabilityWebView
	CapabilityCustomURLScheme
	CapabilityOpenURL
	CapabilityFullscreen
	CapabilityWindowFrame
	CapabilityWindowMinimize
	CapabilityWindowMaximize
	CapabilityPageVisibility
	CapabilityNativeAppearance
	CapabilityReduceMotion
	CapabilitySecretStoreAsync
	CapabilityFontRegistrationAsync
	// CapabilityPreventSleep means PreventSleep can hold the system out of
	// idle sleep. It does not promise a Linux session has logind to ask.
	CapabilityPreventSleep
	// CapabilitySystemProxy means app/proxy.SystemProxy can read the desktop's
	// proxy settings. Linux reads the environment only, and macOS reports a
	// PAC policy as an error.
	CapabilitySystemProxy
	// CapabilityClipboardImageWrite means SetClipboardImage can put a picture on
	// the clipboard synchronously. The browser offers the write only through a
	// Promise, so it reports CapabilityClipboardImageWriteAsync instead.
	CapabilityClipboardImageWrite
	// CapabilityClipboardImageWriteAsync means SetClipboardImageAsync can put a
	// picture on the clipboard, completing before the call returns on a desktop
	// and on the event loop in a browser.
	CapabilityClipboardImageWriteAsync
	// CapabilityFileDrag means files can be taken out of a window, by path
	// (StartFileDrag) or by produced content (StartFilePromiseDrag). A platform
	// without it can still copy files to the clipboard.
	CapabilityFileDrag
	// CapabilityTransparentWindow means Config.Transparent can composite a
	// window over the desktop; without it the window is opaque.
	CapabilityTransparentWindow
	// CapabilityClipboardFilePromise means SetClipboardFilePromises can put
	// files on the clipboard whose content is produced when the user pastes
	// them. Only Windows takes them; macOS and Linux file managers read files
	// by path and cannot ask for a paste's content later.
	CapabilityClipboardFilePromise
	// CapabilityNotificationActivation means an application can own cancellable
	// system notifications and receive activation while its loop is running.
	CapabilityNotificationActivation
	// CapabilityWindowWatermark means native text patterns can cover canvas and
	// embedded native views without receiving input.
	CapabilityWindowWatermark
	// CapabilityElevatedLaunch means StartElevated can start a copy of the
	// program with administrator rights after the system's consent prompt.
	// Only Windows has one.
	CapabilityElevatedLaunch
	// CapabilityClipboardSensitive means SetSensitiveClipboardText can mark
	// copied text for exclusion from clipboard history, cloud sync and clipboard
	// managers, and clear it again by clipboard sequence or ownership without
	// reading the plaintext back.
	CapabilityClipboardSensitive
	// CapabilityUserDataProtection means ProtectUserData can seal data for the
	// signed-in user on this computer. Only Windows (DPAPI) has it.
	CapabilityUserDataProtection
	// CapabilityWindowBlur means a positive Config.WindowBlur radius blurs what
	// lies behind the window.
	CapabilityWindowBlur
	// CapabilityWindowBlurRadius means Config.WindowBlur's radius is honored in
	// points. Without it a positive radius selects the platform's own strength:
	// a system material or a compositor effect.
	CapabilityWindowBlurRadius
	// CapabilityWindowControls means the application draws a custom titlebar
	// window's minimize, maximize and close buttons itself, where the system
	// draws none: Windows and Linux. macOS draws its own traffic lights, so
	// WindowControlsStyle.Appearance has no effect there.
	CapabilityWindowControls
	// CapabilityDynamicWindowTransparency means Config.WindowTransparency
	// can change the native window's composition without reopening it. macOS
	// changes the layer and window opacity; Windows switches the clear between
	// opaque and transparent on a DirectComposition surface.
	CapabilityDynamicWindowTransparency
	// CapabilitySchemeSettings means OpenSchemeSettings can open the system's
	// settings page for choosing a custom URL scheme's default application. Only
	// Windows offers one.
	CapabilitySchemeSettings
	// CapabilityWindowStartHidden means Config.StartHidden keeps a new ordinary
	// window off screen, with no taskbar button and no foreground, until
	// Window.Show puts it on screen. Only Windows honors it.
	CapabilityWindowStartHidden
)

// Capabilities is a set of platform integrations.
type Capabilities uint64

// Has reports whether capability is in the set.
func (capabilities Capabilities) Has(capability Capability) bool {
	return capabilities&Capabilities(capability) != 0
}

// SystemCapabilities reports the integrations this build target provides.
func SystemCapabilities() Capabilities { return nativeCapabilities() }

// Supports reports whether this build target provides capability.
func Supports(capability Capability) bool { return SystemCapabilities().Has(capability) }
