package app

import (
	"fmt"
	"strings"
)

// maxSchemeURL bounds a link handed to another application; Windows' shell
// refuses anything near this long anyway.
const maxSchemeURL = 8192

// reservedSchemes are the schemes OpenSchemeURL refuses: the ones OpenURL
// serves, and the ones whose handler runs or renders what the link carries.
var reservedSchemes = [...]string{
	"http", "https", "mailto", "ftp", "ws", "wss",
	"file", "javascript", "data", "vbscript", "blob", "about",
}

// OpenSchemeURL hands target to the application the system has registered for a
// custom URL scheme, as an editor registers vscode:// or a chat client its own,
// so the application can ask it to open something. The scheme must be a constant
// the application chose: never one taken from a file, a server or a user, because
// the system routes the link to whatever claims it. The scheme is lower case, as
// RFC 3986 writes it; web, mail and file schemes are refused here (OpenURL serves
// the first two, and a link that names a local file is OpenPath's). The target
// must start with scheme and a colon and be printable ASCII, so a caller
// percent-encodes what it embeds. Driver-backed runs record the request, which
// Driver.LastOpenedURL returns, and open nothing.
//
// A nil error means the system accepted the link, not that the application did
// anything with it. SchemeHandlerAvailable says beforehand whether anything has
// claimed the scheme.
func OpenSchemeURL(scheme, target string) error {
	if err := checkSchemeURL(scheme, target); err != nil {
		return err
	}
	if err, handled := driverOpenURL(target); handled {
		return err
	}
	return nativeOpenURL(target)
}

// SchemeHandlerAvailable reports whether an application has registered for a
// custom URL scheme, so a menu can offer only what would open. It reads the
// system's own registry and launches nothing. Linux asks xdg-mime, which runs a
// short process, so call it when a choice is shown and keep the answer; a system
// that cannot tell (Linux without xdg-mime, the web) returns ErrUnsupported, and
// the caller should then offer the choice rather than hide it. An application
// that registers its scheme only when first started (VS Code on Windows) reads
// as unavailable until then. The scheme follows OpenSchemeURL's rules.
func SchemeHandlerAvailable(scheme string) (bool, error) {
	if err := checkScheme(scheme); err != nil {
		return false, err
	}
	if available, handled := driverSchemeHandler(scheme); handled {
		return available, nil
	}
	return nativeSchemeHandlerAvailable(scheme)
}

// checkScheme accepts a lower-case RFC 3986 scheme that is not reserved.
func checkScheme(scheme string) error {
	if scheme == "" || len(scheme) > 32 {
		return fmt.Errorf("app: URL scheme %q must be 1 to 32 characters", scheme)
	}
	for index := 0; index < len(scheme); index++ {
		character := scheme[index]
		letter := character >= 'a' && character <= 'z'
		if !letter && (index == 0 || !(character >= '0' && character <= '9' || character == '+' || character == '-' || character == '.')) {
			return fmt.Errorf("app: URL scheme %q must be lower-case letters, digits, +, - and ., starting with a letter", scheme)
		}
	}
	for _, reserved := range reservedSchemes {
		if scheme == reserved {
			return fmt.Errorf("app: URL scheme %q is not for OpenSchemeURL", scheme)
		}
	}
	return nil
}

func checkSchemeURL(scheme, target string) error {
	if err := checkScheme(scheme); err != nil {
		return err
	}
	if len(target) > maxSchemeURL {
		return fmt.Errorf("app: %s URL is longer than %d bytes", scheme, maxSchemeURL)
	}
	if len(target) <= len(scheme) || !strings.EqualFold(target[:len(scheme)], scheme) || target[len(scheme)] != ':' {
		return fmt.Errorf("app: URL does not start with %s:", scheme)
	}
	for index := 0; index < len(target); index++ {
		if character := target[index]; character <= ' ' || character >= 0x7f {
			return fmt.Errorf("app: %s URL holds a byte (0x%02x) that must be percent-encoded", scheme, character)
		}
	}
	return nil
}

// SchemeRoute is the application the system uses for a custom URL scheme.
type SchemeRoute struct {
	// Handler names that application: a bundle identifier on macOS, an
	// executable path on Windows, a desktop entry file on Linux. Empty when no
	// single application handles the scheme (including when Windows would open
	// its app chooser rather than a registered default).
	Handler string
	// ThisApp reports whether Handler is this application.
	ThisApp bool
	// Association preserves the platform's prior association state for
	// ReleaseSchemeHandler, including Windows registry values, value types,
	// command arguments, or the absence of a per-user override. Callers should
	// store and pass Association rather than synthesizing a handler command
	// from Handler; passing Handler remains supported where appropriate.
	Association string
}

// DefaultSchemeRoute reports which application the system routes a custom URL
// scheme to, so a setting can say whether the scheme's links open here or in
// another program. It reads the system's own registration and launches nothing.
// Where SchemeHandlerAvailable only says whether anything claims the scheme,
// this tells this application apart from another, which is what a "handle these
// links" choice has to show. A platform that cannot tell them apart returns
// ErrUnsupported, and the caller should then offer the choice without claiming a
// current state. The scheme follows OpenSchemeURL's rules.
func DefaultSchemeRoute(scheme string) (SchemeRoute, error) {
	if err := checkScheme(scheme); err != nil {
		return SchemeRoute{}, err
	}
	if route, handled := driverSchemeRoute(scheme); handled {
		return route, nil
	}
	return nativeSchemeRoute(scheme)
}

// ClaimSchemeHandler makes this application the system's handler for the custom
// URL scheme, so scheme:// links open here. It changes the user's association,
// which a setting asks for first rather than the application doing on its own.
// On Windows, when an existing Default Apps association or UserChoice keeps
// routing links to another program, it rolls back only the keys and values
// this call changed and registers this application's URL association capability
// so the user can choose it in System Settings (see OpenSchemeSettings). The
// scheme follows OpenSchemeURL's rules.
func ClaimSchemeHandler(scheme string) error {
	if err := checkScheme(scheme); err != nil {
		return err
	}
	if err, handled := driverClaimScheme(scheme); handled {
		return err
	}
	return nativeClaimScheme(scheme)
}

// ReleaseSchemeHandler stops this application from being the custom URL scheme's
// handler. previous should be the Association (or Handler) DefaultSchemeRoute
// reported before this application held the scheme; the platform restores the
// prior association when it holds one. Without one, Windows removes only this
// application's own association keys, macOS hands the scheme to another
// application that opens it, and Linux returns ErrUnsupported; the caller can
// then send the user to the system's own settings. macOS fails when nothing else
// opens the scheme, since it cannot clear a handler this application declares.
// On Windows, previous is validated before anything is written: a saved
// association that is malformed, from another version, or names an unsafe
// command, and a plain handler that is not an absolute path, return an error
// and leave the registry unchanged.
// The scheme follows OpenSchemeURL's rules.
func ReleaseSchemeHandler(scheme, previous string) error {
	if err := checkScheme(scheme); err != nil {
		return err
	}
	if err, handled := driverReleaseScheme(scheme, previous); handled {
		return err
	}
	return nativeReleaseScheme(scheme, previous)
}

// OpenSchemeSettings opens the operating system's settings page for choosing
// the default application for scheme, on platforms that offer one (see
// CapabilitySchemeSettings). On Windows it ensures the application's URL
// association capability is registered for scheme and opens Default Apps for
// the running application. Platforms without per-scheme default-app settings
// return ErrUnsupported. The scheme follows OpenSchemeURL's rules.
func OpenSchemeSettings(scheme string) error {
	if err := checkScheme(scheme); err != nil {
		return err
	}
	if err, handled := driverOpenSchemeSettings(scheme); handled {
		return err
	}
	return nativeOpenSchemeSettings(scheme)
}
