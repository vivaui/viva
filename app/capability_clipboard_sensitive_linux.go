//go:build !viva_host && linux && !android

package app

import linuxplatform "github.com/vivaui/viva/internal/platform/linux"

// clipboardSensitiveCapability follows what the running Linux shell can do: the
// GTK shell without gtk_clipboard_set_with_data cannot advertise the password
// manager hint, so SetSensitiveClipboardText would only return ErrUnsupported.
func clipboardSensitiveCapability() Capability {
	if linuxplatform.SupportsSensitiveClipboard() {
		return CapabilityClipboardSensitive
	}
	return 0
}
