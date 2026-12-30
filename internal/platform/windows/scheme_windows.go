//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	assocQueryString      = systemDLL("shlwapi.dll").NewProc("AssocQueryStringW")
	regSetValueEx         = advapi.NewProc("RegSetValueExW")
	shChangeNotify        = shell.NewProc("SHChangeNotify")
	versionDLL            = systemDLL("version.dll")
	getFileVersionSizeW   = versionDLL.NewProc("GetFileVersionInfoSizeW")
	getFileVersionInfoW   = versionDLL.NewProc("GetFileVersionInfoW")
	verQueryValueW        = versionDLL.NewProc("VerQueryValueW")
	shcneAssocChangedFlag = uintptr(0x08000000)
	shcnfIDListFlag       = uintptr(0x0000)
)

// An association string is schemeAssociationTag followed by the JSON of a
// schemeAssociation whose "v" is schemeAssociationVersion. A string with the tag
// that is too long, does not decode, carries another version or fails
// validation is an error, never a legacy value. A string without the tag is a
// legacy absolute executable path, as earlier releases stored.
const (
	schemeAssociationTag     = "viva-win-assoc:"
	schemeAssociationVersion = 1
	maxSchemeAssociation     = 64 << 10
	maxSchemeRegValueBytes   = 8 << 10 // UTF-16 data of one snapshot value
	maxSchemeHandlerPath     = 32767   // the longest Windows path, in UTF-16 units
	maxSchemeProgID          = 512
)

const (
	assocfIsProtocol = 0x00001000 // pszAssoc names a URL protocol, not a file extension
	assocStrCommand  = 1          // ASSOCSTR_COMMAND: the open verb's command line
	assocStrExe      = 2          // ASSOCSTR_EXECUTABLE: the handler program

	hresultNoAssociation = 0x80070483 // HRESULT_FROM_WIN32(ERROR_NO_ASSOCIATION)
	hresultMoreData      = 0x80070ea4 // HRESULT_FROM_WIN32(ERROR_MORE_DATA)
	hresultNoBuffer      = 0x8007007a // HRESULT_FROM_WIN32(ERROR_INSUFFICIENT_BUFFER)
)

// SchemeHandlerAvailable reports whether an application is registered for a URL
// scheme such as "vscode", as ShellExecute would route it.
func SchemeHandlerAvailable(scheme string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(scheme)
	if err != nil {
		return false, err
	}
	var command [1024]uint16
	length := uint32(len(command))
	result, _, _ := assocQueryString.Call(assocfIsProtocol, assocStrCommand,
		uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&command[0])), uintptr(unsafe.Pointer(&length)))
	switch uint32(result) {
	case 0, 1, hresultMoreData, hresultNoBuffer: // S_OK, S_FALSE, or a command too long for the buffer
		return true, nil
	case hresultNoAssociation:
		return false, nil
	}
	return false, fmt.Errorf("windows: look up URL scheme handler: HRESULT 0x%08x", uint32(result))
}

// DefaultSchemeHandler reports the executable the system routes scheme to and
// whether it is this program. Windows' own OpenWith.exe app-picker stub is
// reported as empty so callers do not display or persist it as an owner.
func DefaultSchemeHandler(scheme string) (handler string, thisApp bool, err error) {
	handler, _, thisApp, err = DefaultSchemeAssociation(scheme)
	return handler, thisApp, err
}

// DefaultSchemeAssociation reports the active executable handler, an opaque
// association snapshot string for ReleaseSchemeHandler, and whether the scheme
// currently resolves to this application.
func DefaultSchemeAssociation(scheme string) (handler, association string, thisApp bool, err error) {
	return defaultSchemeManager().defaultAssociation(scheme)
}

// ClaimSchemeHandler makes this program the scheme's handler for the current
// user. When Windows keeps another application (for example due to
// RegisteredApplications / Capabilities or UserChoice), it restores only the
// keys and values it touched and registers this program under
// Capabilities\URLAssociations so Windows Default Apps lists it.
func ClaimSchemeHandler(scheme string) error {
	return defaultSchemeManager().claim(scheme)
}

// ReleaseSchemeHandler restores the association saved in previous, or removes
// this program's own registration when previous is empty.
func ReleaseSchemeHandler(scheme, previous string) error {
	return defaultSchemeManager().release(scheme, previous)
}

// OpenSchemeSettings registers this application's URL association capability for
// scheme and opens Windows Default Apps settings for this application.
func OpenSchemeSettings(scheme string) error {
	return defaultSchemeManager().openSettings(scheme)
}

type schemeManager struct {
	softwarePrefix string
	classesPrefix  string
	urlAssocPrefix string
	appID          func() (string, error)
	appName        func(exe string) string
	executable     func() (string, error)
	lookupRoute    func(scheme, exe string) (handler string, thisApp bool, err error)
	notify         func()
	openURL        func(target string) error
}

func defaultSchemeManager() schemeManager {
	return schemeManager{
		softwarePrefix: "Software",
		classesPrefix:  `Software\Classes`,
		urlAssocPrefix: `Software\Microsoft\Windows\Shell\Associations\UrlAssociations`,
		appID:          currentApplicationID,
		appName:        readExecutableProductName,
		executable:     os.Executable,
		lookupRoute:    assocQueryRoute,
		notify:         notifyAssociationsChanged,
		openURL:        OpenURL,
	}
}

func notifyAssociationsChanged() {
	_, _, _ = shChangeNotify.Call(shcneAssocChangedFlag, shcnfIDListFlag, 0, 0)
}

func assocQueryRoute(scheme, exe string) (string, bool, error) {
	name, err := syscall.UTF16PtrFromString(scheme)
	if err != nil {
		return "", false, err
	}
	var path [1024]uint16
	length := uint32(len(path))
	result, _, _ := assocQueryString.Call(assocfIsProtocol, assocStrExe,
		uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&length)))
	switch uint32(result) {
	case 0, 1, hresultMoreData, hresultNoBuffer:
		handler := syscall.UTF16ToString(path[:])
		if handler == "" {
			return "", false, nil
		}
		thisApp := sameExecutablePath(exe, handler)
		if !thisApp && isOpenWithExecutable(handler) {
			return "", false, nil
		}
		return handler, thisApp, nil
	case hresultNoAssociation:
		return "", false, nil
	}
	return "", false, fmt.Errorf("windows: look up URL scheme handler: HRESULT 0x%08x", uint32(result))
}

func (m schemeManager) effectiveAppID(exe string) string {
	if m.appID != nil {
		if id, err := m.appID(); err == nil && strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
	}
	return fallbackAppID(exe)
}

func fallbackAppID(exe string) string {
	clean := filepath.Clean(strings.TrimSpace(exe))
	if clean == "" || clean == "." {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '-' || r == '_':
			b.WriteRune(r)
		}
	}
	token := strings.Trim(b.String(), "._-")
	if token == "" {
		token = "app"
	}
	sum, err := systemSHA256([]byte(strings.ToLower(clean)))
	if err != nil {
		return ""
	}
	return "viva." + token + "." + hex.EncodeToString(sum[:4])
}

var cryptHashCertificate = crypt32.NewProc("CryptHashCertificate")

// systemSHA256 is the SHA-256 of data, from the system: crypto/sha256 links a
// 32 MiB buffer into every application. CryptHashCertificate hashes any bytes.
func systemSHA256(data []byte) (sum [32]byte, err error) {
	const calgSHA256 = 0x800c
	size := uint32(len(sum))
	result, _, failure := cryptHashCertificate.Call(0, calgSHA256, 0, uintptr(unsafe.Pointer(unsafe.SliceData(data))),
		uintptr(len(data)), uintptr(unsafe.Pointer(&sum)), uintptr(unsafe.Pointer(&size)))
	if result == 0 || size != uint32(len(sum)) {
		return sum, fmt.Errorf("windows: hash with SHA-256: %w", failure)
	}
	return sum, nil
}

func (m schemeManager) effectiveAppName(exe string) string {
	if m.appName != nil {
		if name := strings.TrimSpace(m.appName(exe)); name != "" {
			return name
		}
	}
	base := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	if base != "" {
		return base
	}
	return "Application"
}

func (m schemeManager) schemeClassPath(scheme string) string {
	return m.classesPrefix + `\` + scheme
}

func (m schemeManager) progID(appID, scheme string) string {
	if appID == "" {
		return ""
	}
	return appID + "." + scheme
}

func (m schemeManager) progIDClassPath(appID, scheme string) string {
	return m.classesPrefix + `\` + m.progID(appID, scheme)
}

func (m schemeManager) capabilitiesPath(appID string) string {
	return m.softwarePrefix + `\` + appID + `\Capabilities`
}

func (m schemeManager) registeredApplicationsPath() string {
	return m.softwarePrefix + `\RegisteredApplications`
}

type schemeRegValue struct {
	Present bool   `json:"p,omitempty"`
	Type    uint32 `json:"t,omitempty"`
	Data    []byte `json:"d,omitempty"`
}

func (v schemeRegValue) equals(other schemeRegValue) bool {
	if v.Present != other.Present || v.Type != other.Type || len(v.Data) != len(other.Data) {
		return false
	}
	for i := range v.Data {
		if v.Data[i] != other.Data[i] {
			return false
		}
	}
	return true
}

func (v schemeRegValue) asString() string {
	if !v.Present || len(v.Data) == 0 {
		return ""
	}
	switch v.Type {
	case registry.SZ, registry.EXPAND_SZ:
		units := make([]uint16, len(v.Data)/2)
		for i := range units {
			units[i] = uint16(v.Data[2*i]) | uint16(v.Data[2*i+1])<<8
		}
		return syscall.UTF16ToString(units)
	}
	return ""
}

type schemeClassSnapshot struct {
	BaseExisted  bool           `json:"base,omitempty"`
	BaseDefault  schemeRegValue `json:"base_def,omitempty"`
	URLProtocol  schemeRegValue `json:"url_proto,omitempty"`
	ShellExisted bool           `json:"shell,omitempty"`
	OpenExisted  bool           `json:"open,omitempty"`
	CmdExisted   bool           `json:"cmd,omitempty"`
	CmdDefault   schemeRegValue `json:"cmd_def,omitempty"`
}

type schemeCapabilitySnapshot struct {
	Recorded        bool           `json:"rec,omitempty"`
	ProgBaseExisted bool           `json:"prog_base,omitempty"`
	ProgDefault     schemeRegValue `json:"prog_def,omitempty"`
	ProgURLProtocol schemeRegValue `json:"prog_url_proto,omitempty"`
	ProgIconExisted bool           `json:"prog_icon,omitempty"`
	ProgIconDefault schemeRegValue `json:"prog_icon_def,omitempty"`
	ProgShellExist  bool           `json:"prog_shell,omitempty"`
	ProgOpenExist   bool           `json:"prog_open,omitempty"`
	ProgCmdExist    bool           `json:"prog_cmd,omitempty"`
	ProgCmdDefault  schemeRegValue `json:"prog_cmd_def,omitempty"`

	AppKeyExisted   bool           `json:"app_key,omitempty"`
	CapKeyExisted   bool           `json:"cap_key,omitempty"`
	AppName         schemeRegValue `json:"app_name,omitempty"`
	AppDesc         schemeRegValue `json:"app_desc,omitempty"`
	AppIcon         schemeRegValue `json:"app_icon,omitempty"`
	URLAssocExisted bool           `json:"url_assoc,omitempty"`
	URLAssocValue   schemeRegValue `json:"url_assoc_val,omitempty"`
	RegAppValue     schemeRegValue `json:"reg_app,omitempty"`
}

func (s schemeCapabilitySnapshot) hasAny() bool {
	return s.ProgBaseExisted || s.AppKeyExisted || s.CapKeyExisted || s.URLAssocExisted || s.RegAppValue.Present
}

type schemeAssociation struct {
	Version    int                      `json:"v"`
	Handler    string                   `json:"handler,omitempty"`
	UserChoice string                   `json:"user_choice,omitempty"`
	HKCU       schemeClassSnapshot      `json:"hkcu,omitempty"`
	Capability schemeCapabilitySnapshot `json:"cap,omitempty"`
}

func encodeSchemeAssociation(assoc schemeAssociation) (string, error) {
	raw, err := json.Marshal(assoc)
	if err != nil {
		return "", err
	}
	return schemeAssociationTag + string(raw), nil
}

// decodeSchemeAssociation reports whether previous carries the association tag
// and, when it does, the validated snapshot or why it cannot be used. The string
// comes back from the application's storage, so it is untrusted.
func decodeSchemeAssociation(previous string) (assoc schemeAssociation, tagged bool, err error) {
	if !strings.HasPrefix(previous, schemeAssociationTag) {
		return schemeAssociation{}, false, nil
	}
	if len(previous) > maxSchemeAssociation {
		return schemeAssociation{}, true, fmt.Errorf("windows: saved URL scheme association is longer than %d bytes", maxSchemeAssociation)
	}
	body := []byte(strings.TrimPrefix(previous, schemeAssociationTag))
	var header struct {
		Version int `json:"v"`
	}
	if err := json.Unmarshal(body, &header); err != nil {
		return schemeAssociation{}, true, fmt.Errorf("windows: saved URL scheme association is malformed: %w", err)
	}
	if header.Version != schemeAssociationVersion {
		return schemeAssociation{}, true, fmt.Errorf("windows: saved URL scheme association has version %d, want %d", header.Version, schemeAssociationVersion)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&assoc); err != nil {
		return schemeAssociation{}, true, fmt.Errorf("windows: saved URL scheme association is malformed: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return schemeAssociation{}, true, errors.New("windows: saved URL scheme association has trailing data")
	}
	if err := assoc.validate(); err != nil {
		return schemeAssociation{}, true, err
	}
	return assoc, true, nil
}

// validate checks every value release could write back to the registry.
func (assoc schemeAssociation) validate() error {
	if err := checkSchemeText("handler", assoc.Handler, maxSchemeHandlerPath); err != nil {
		return err
	}
	if err := checkSchemeText("UserChoice", assoc.UserChoice, maxSchemeProgID); err != nil {
		return err
	}
	hkcu, capability := assoc.HKCU, assoc.Capability
	for _, value := range []struct {
		name  string
		value schemeRegValue
	}{
		{"scheme default", hkcu.BaseDefault}, {"URL Protocol", hkcu.URLProtocol},
		{"ProgID default", capability.ProgDefault}, {"ProgID URL Protocol", capability.ProgURLProtocol},
		{"ProgID icon", capability.ProgIconDefault}, {"ApplicationName", capability.AppName},
		{"ApplicationDescription", capability.AppDesc}, {"ApplicationIcon", capability.AppIcon},
		{"URLAssociations", capability.URLAssocValue}, {"RegisteredApplications", capability.RegAppValue},
	} {
		if _, err := schemeRegString(value.value); err != nil {
			return fmt.Errorf("windows: saved URL scheme association: %s: %w", value.name, err)
		}
	}
	if err := checkSchemeCommand(hkcu.CmdDefault); err != nil {
		return fmt.Errorf("windows: saved URL scheme association: open command: %w", err)
	}
	if err := checkSchemeCommand(capability.ProgCmdDefault); err != nil {
		return fmt.Errorf("windows: saved URL scheme association: ProgID open command: %w", err)
	}
	return nil
}

func checkSchemeText(name, value string, limit int) error {
	if len(value) > limit {
		return fmt.Errorf("windows: saved URL scheme association: %s is longer than %d bytes", name, limit)
	}
	if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return fmt.Errorf("windows: saved URL scheme association: %s holds invalid characters", name)
	}
	return nil
}

// schemeRegString returns a snapshot value as text, refusing anything but a
// bounded, well-formed REG_SZ or REG_EXPAND_SZ.
func schemeRegString(value schemeRegValue) (string, error) {
	if !value.Present {
		if value.Type != 0 || len(value.Data) != 0 {
			return "", errors.New("an absent value carries data")
		}
		return "", nil
	}
	if value.Type != registry.SZ && value.Type != registry.EXPAND_SZ {
		return "", fmt.Errorf("registry type %d is not REG_SZ or REG_EXPAND_SZ", value.Type)
	}
	if len(value.Data) > maxSchemeRegValueBytes {
		return "", fmt.Errorf("value is longer than %d bytes", maxSchemeRegValueBytes)
	}
	if len(value.Data)%2 != 0 {
		return "", errors.New("value is not UTF-16")
	}
	units := make([]uint16, len(value.Data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(value.Data[2*i:])
	}
	for len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	for i := 0; i < len(units); i++ {
		switch unit := units[i]; {
		case unit == 0:
			return "", errors.New("value holds an embedded NUL")
		case utf16.IsSurrogate(rune(unit)):
			if unit >= 0xdc00 || i+1 == len(units) || units[i+1] < 0xdc00 || units[i+1] > 0xdfff {
				return "", errors.New("value is not valid UTF-16")
			}
			i++
		}
	}
	return string(utf16.Decode(units)), nil
}

// checkSchemeCommand accepts an absent command or one whose program, after
// environment expansion, is an absolute path or a bare .exe name, and is not
// Windows' app chooser.
func checkSchemeCommand(value schemeRegValue) error {
	command, err := schemeRegString(value)
	if err != nil || !value.Present {
		return err
	}
	if value.Type == registry.EXPAND_SZ {
		if command, err = registry.ExpandString(command); err != nil {
			return err
		}
	}
	return checkSchemeExecutable(commandExecutable(command))
}

func checkSchemeExecutable(exe string) error {
	switch {
	case exe == "":
		return errors.New("names no program")
	case strings.ContainsAny(exe, "\"\x00") || strings.ContainsFunc(exe, unicode.IsControl):
		return errors.New("program path holds invalid characters")
	case isOpenWithExecutable(exe):
		return errors.New("names Windows' app chooser")
	case filepath.IsAbs(exe):
		return nil
	case !strings.ContainsAny(exe, `\/:`) && strings.EqualFold(filepath.Ext(exe), ".exe"):
		return nil
	}
	return fmt.Errorf("program %q is neither an absolute path nor a bare .exe name", exe)
}

// checkLegacySchemeHandler validates a previous value without the association
// tag: an absolute executable path that release writes as `"<path>" "%1"`.
func checkLegacySchemeHandler(path string) error {
	if len(path) > maxSchemeHandlerPath {
		return fmt.Errorf("windows: saved URL scheme handler is longer than %d bytes", maxSchemeHandlerPath)
	}
	if !utf8.ValidString(path) || strings.ContainsAny(path, "\"\x00") || strings.ContainsFunc(path, unicode.IsControl) {
		return errors.New("windows: saved URL scheme handler holds invalid characters")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("windows: saved URL scheme handler %q is not an absolute path", path)
	}
	return nil
}

func (m schemeManager) defaultAssociation(scheme string) (handler, association string, thisApp bool, err error) {
	exe, exeErr := m.executable()
	if exeErr != nil {
		return "", "", false, exeErr
	}
	handler, thisApp, err = m.lookupRoute(scheme, exe)
	if err != nil {
		return "", "", false, err
	}
	if thisApp {
		return handler, "", true, nil
	}
	hkcu := m.snapshotSchemeClass(scheme)
	if hkcuIsOurs(hkcu, exe) {
		// Stale HKCU override from this executable while UserChoice/Capabilities
		// routes elsewhere: release should remove our stale keys rather than
		// restoring ourselves.
		hkcu = schemeClassSnapshot{}
	}
	var capSnap schemeCapabilitySnapshot
	if id := m.effectiveAppID(exe); id != "" {
		capSnap = m.stripOwnedCapability(scheme, id, exe, m.snapshotCapability(scheme, id))
	}
	userChoice := m.userChoiceProgID(scheme)
	if handler == "" && !hkcu.BaseExisted && userChoice == "" && !capSnap.hasAny() {
		return "", "", false, nil
	}
	association, err = encodeSchemeAssociation(schemeAssociation{
		Version:    1,
		Handler:    handler,
		UserChoice: userChoice,
		HKCU:       hkcu,
		Capability: capSnap,
	})
	if err != nil {
		return "", "", false, err
	}
	return handler, association, false, nil
}

func (m schemeManager) claim(scheme string) error {
	exe, err := m.executable()
	if err != nil {
		return err
	}
	snap := m.snapshotSchemeClass(scheme)
	rollback := func(cause error) error {
		_, err := m.restoreSchemeClass(scheme, exe, snap)
		return errors.Join(cause, err)
	}
	if err := m.writeSchemeCommand(scheme, exe); err != nil {
		return rollback(err)
	}
	_, thisApp, routeErr := m.lookupRoute(scheme, exe)
	if routeErr != nil {
		return rollback(routeErr)
	}
	if thisApp {
		return nil
	}
	if err := rollback(nil); err != nil {
		return err
	}
	id := m.effectiveAppID(exe)
	if id == "" {
		return nil
	}
	return m.ensureCapability(scheme, id, exe)
}

func (m schemeManager) release(scheme, previous string) error {
	exe, err := m.executable()
	if err != nil {
		return err
	}
	// previous comes back from the application's storage: check it before
	// anything is written, and never read a tagged value as a legacy path.
	assoc, tagged, err := decodeSchemeAssociation(previous)
	if err != nil {
		return err
	}
	if !tagged && previous != "" {
		if err := checkLegacySchemeHandler(previous); err != nil {
			return err
		}
	}
	var change registryChange
	defer func() {
		if change.changed && m.notify != nil {
			m.notify()
		}
	}()
	restoreHKCU := func(snap schemeClassSnapshot) {
		change.note(m.restoreSchemeClass(scheme, exe, snap))
	}

	id := m.effectiveAppID(exe)
	userChoiceIsOurs := id != "" && strings.EqualFold(m.userChoiceProgID(scheme), m.progID(id, scheme))
	if !userChoiceIsOurs && id != "" {
		change.note(m.removeCapability(scheme, id, exe, assoc.Capability))
	}
	_, thisApp, err := m.lookupRoute(scheme, exe)
	if err != nil {
		return errors.Join(change.err, err)
	}
	hkcu := m.snapshotSchemeClass(scheme)
	ours := hkcuIsOurs(hkcu, exe)

	switch {
	case previous == "":
		if ours || (thisApp && !userChoiceIsOurs) {
			restoreHKCU(schemeClassSnapshot{})
		}
	case tagged:
		if userChoiceIsOurs {
			// Windows routes through our ProgID via UserChoice: keep it, and clear
			// only an HKCU override of ours left behind.
			if ours {
				restoreHKCU(assoc.HKCU)
			}
		} else if (thisApp || ours || !hkcu.BaseExisted) && !hkcu.equals(assoc.HKCU) {
			// When another program has written HKCU since, it is not overwritten
			// with an older snapshot.
			restoreHKCU(assoc.HKCU)
		}
	case sameExecutablePath(exe, previous) || isOpenWithExecutable(previous):
		if (thisApp || ours) && (!userChoiceIsOurs || ours) {
			restoreHKCU(schemeClassSnapshot{})
		}
	case !userChoiceIsOurs && ours:
		err := writeRegistryCommand(m.schemeClassPath(scheme), previous)
		change.note(err == nil, err)
	}
	return change.err
}

func (m schemeManager) openSettings(scheme string) error {
	exe, err := m.executable()
	if err != nil {
		return err
	}
	id := m.effectiveAppID(exe)
	if id != "" && exe != "" {
		if capErr := m.ensureCapability(scheme, id, exe); capErr != nil {
			return capErr
		}
	}
	target := "ms-settings:defaultapps"
	if id != "" {
		target += "?registeredAppUser=" + id
	}
	return m.openURL(target)
}

func (s schemeClassSnapshot) equals(other schemeClassSnapshot) bool {
	return s.BaseExisted == other.BaseExisted &&
		s.ShellExisted == other.ShellExisted &&
		s.OpenExisted == other.OpenExisted &&
		s.CmdExisted == other.CmdExisted &&
		s.BaseDefault.equals(other.BaseDefault) &&
		s.URLProtocol.equals(other.URLProtocol) &&
		s.CmdDefault.equals(other.CmdDefault)
}

func (m schemeManager) writeSchemeCommand(scheme, exe string) error {
	basePath := m.schemeClassPath(scheme)
	base, _, err := registry.CreateKey(registry.CURRENT_USER, basePath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	err = base.SetStringValue("", "URL:"+scheme)
	if err == nil {
		err = base.SetStringValue("URL Protocol", "")
	}
	base.Close()
	if err != nil {
		return err
	}
	return writeRegistryCommand(basePath, exe)
}

func writeRegistryCommand(basePath, exe string) error {
	command, _, err := registry.CreateKey(registry.CURRENT_USER, basePath+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer command.Close()
	return command.SetStringValue("", `"`+exe+`" "%1"`)
}

func (m schemeManager) snapshotSchemeClass(scheme string) schemeClassSnapshot {
	basePath := m.schemeClassPath(scheme)
	if !registryKeyExists(registry.CURRENT_USER, basePath) {
		return schemeClassSnapshot{}
	}
	shellPath := basePath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`
	snap := schemeClassSnapshot{
		BaseExisted:  true,
		BaseDefault:  readRegistryRawValue(registry.CURRENT_USER, basePath, ""),
		URLProtocol:  readRegistryRawValue(registry.CURRENT_USER, basePath, "URL Protocol"),
		ShellExisted: registryKeyExists(registry.CURRENT_USER, shellPath),
		OpenExisted:  registryKeyExists(registry.CURRENT_USER, openPath),
		CmdExisted:   registryKeyExists(registry.CURRENT_USER, cmdPath),
	}
	if snap.CmdExisted {
		snap.CmdDefault = readRegistryRawValue(registry.CURRENT_USER, cmdPath, "")
	}
	return snap
}

// restoreSchemeClass undoes writeSchemeCommand for exe, bottom-up. A value the
// snapshot recorded goes back with its type; one it did not is removed only
// while it still holds what writeSchemeCommand wrote, and a key it did not
// record is removed only once empty, so sibling verbs, other values and edits
// made since the snapshot survive.
func (m schemeManager) restoreSchemeClass(scheme, exe string, snap schemeClassSnapshot) (bool, error) {
	root := registry.CURRENT_USER
	basePath := m.schemeClassPath(scheme)
	shellPath := basePath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`
	var change registryChange
	prune := func(path string, existed bool) {
		if !existed {
			change.note(deleteKeyIfEmpty(root, path))
		}
	}
	change.note(restoreSchemeValue(root, cmdPath, "", snap.CmdDefault, schemeCommandValue(exe)))
	prune(cmdPath, snap.CmdExisted)
	prune(openPath, snap.OpenExisted)
	prune(shellPath, snap.ShellExisted)
	change.note(restoreSchemeValue(root, basePath, "", snap.BaseDefault, "URL:"+scheme))
	change.note(restoreSchemeValue(root, basePath, "URL Protocol", snap.URLProtocol, ""))
	prune(basePath, snap.BaseExisted)
	return change.changed, change.err
}

// hkcuIsOurs reports whether the per-user open command is exactly the one
// writeSchemeCommand writes for exe. Another command naming the same program,
// or one that only expands to it, belongs to someone else.
func hkcuIsOurs(snap schemeClassSnapshot, exe string) bool {
	return snap.CmdExisted && isExactSZ(snap.CmdDefault, schemeCommandValue(exe))
}

func (m schemeManager) snapshotCapability(scheme, appID string) schemeCapabilitySnapshot {
	progPath := m.progIDClassPath(appID, scheme)
	iconPath := progPath + `\DefaultIcon`
	shellPath := progPath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`
	appPath := m.softwarePrefix + `\` + appID
	capPath := m.capabilitiesPath(appID)
	urlAssocPath := capPath + `\URLAssociations`

	snap := schemeCapabilitySnapshot{
		Recorded:        true,
		ProgBaseExisted: registryKeyExists(registry.CURRENT_USER, progPath),
		ProgIconExisted: registryKeyExists(registry.CURRENT_USER, iconPath),
		ProgShellExist:  registryKeyExists(registry.CURRENT_USER, shellPath),
		ProgOpenExist:   registryKeyExists(registry.CURRENT_USER, openPath),
		ProgCmdExist:    registryKeyExists(registry.CURRENT_USER, cmdPath),
		AppKeyExisted:   registryKeyExists(registry.CURRENT_USER, appPath),
		CapKeyExisted:   registryKeyExists(registry.CURRENT_USER, capPath),
		URLAssocExisted: registryKeyExists(registry.CURRENT_USER, urlAssocPath),
		RegAppValue:     readRegistryRawValue(registry.CURRENT_USER, m.registeredApplicationsPath(), appID),
	}
	if snap.ProgBaseExisted {
		snap.ProgDefault = readRegistryRawValue(registry.CURRENT_USER, progPath, "")
		snap.ProgURLProtocol = readRegistryRawValue(registry.CURRENT_USER, progPath, "URL Protocol")
	}
	if snap.ProgIconExisted {
		snap.ProgIconDefault = readRegistryRawValue(registry.CURRENT_USER, iconPath, "")
	}
	if snap.ProgCmdExist {
		snap.ProgCmdDefault = readRegistryRawValue(registry.CURRENT_USER, cmdPath, "")
	}
	if snap.CapKeyExisted {
		snap.AppName = readRegistryRawValue(registry.CURRENT_USER, capPath, "ApplicationName")
		snap.AppDesc = readRegistryRawValue(registry.CURRENT_USER, capPath, "ApplicationDescription")
		snap.AppIcon = readRegistryRawValue(registry.CURRENT_USER, capPath, "ApplicationIcon")
	}
	if snap.URLAssocExisted {
		snap.URLAssocValue = readRegistryRawValue(registry.CURRENT_USER, urlAssocPath, scheme)
	}
	return snap
}

func (m schemeManager) stripOwnedCapability(scheme, appID, exe string, snap schemeCapabilitySnapshot) schemeCapabilitySnapshot {
	progID := m.progID(appID, scheme)
	capPath := m.capabilitiesPath(appID)
	urlAssocPath := capPath + `\URLAssociations`

	if snap.ProgBaseExisted && m.progIDIsOnlyOurs(scheme, appID, exe, snap) {
		snap.ProgBaseExisted = false
		snap.ProgDefault = schemeRegValue{}
		snap.ProgURLProtocol = schemeRegValue{}
		snap.ProgIconExisted = false
		snap.ProgIconDefault = schemeRegValue{}
		snap.ProgShellExist = false
		snap.ProgOpenExist = false
		snap.ProgCmdExist = false
		snap.ProgCmdDefault = schemeRegValue{}
	}
	if snap.URLAssocExisted && isExactSZ(snap.URLAssocValue, progID) {
		snap.URLAssocValue = schemeRegValue{}
		if registryKeyHasOnlyValuesAndNoSubkeys(registry.CURRENT_USER, urlAssocPath, scheme) {
			snap.URLAssocExisted = false
		}
	}
	if snap.CapKeyExisted && !snap.URLAssocExisted && m.capabilitiesRootIsOnlyOurs(scheme, appID, exe, snap) {
		snap.CapKeyExisted = false
		snap.AppName = schemeRegValue{}
		snap.AppDesc = schemeRegValue{}
		snap.AppIcon = schemeRegValue{}
		if registryKeyHasOnlySubkeysAndNoValues(registry.CURRENT_USER, m.softwarePrefix+`\`+appID, "Capabilities") {
			snap.AppKeyExisted = false
		}
		if isExactSZ(snap.RegAppValue, capPath) {
			snap.RegAppValue = schemeRegValue{}
		}
	}
	return snap
}

func (m schemeManager) progIDIsOnlyOurs(scheme, appID, exe string, snap schemeCapabilitySnapshot) bool {
	progPath := m.progIDClassPath(appID, scheme)
	iconPath := progPath + `\DefaultIcon`
	shellPath := progPath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`

	if snap.ProgDefault.Present && !isExactSZ(snap.ProgDefault, "URL:"+scheme) {
		return false
	}
	if snap.ProgURLProtocol.Present && !isExactSZ(snap.ProgURLProtocol, "") {
		return false
	}
	if snap.ProgIconExisted {
		if snap.ProgIconDefault.Present && !isExactSZ(snap.ProgIconDefault, `"`+exe+`",0`) {
			return false
		}
		if !registryKeyHasOnlyValuesAndNoSubkeys(registry.CURRENT_USER, iconPath, "") {
			return false
		}
	}
	if snap.ProgCmdExist {
		if snap.ProgCmdDefault.Present && !isExactSZ(snap.ProgCmdDefault, `"`+exe+`" "%1"`) {
			return false
		}
		if !registryKeyHasOnlyValuesAndNoSubkeys(registry.CURRENT_USER, cmdPath, "") {
			return false
		}
	}
	if snap.ProgOpenExist && !registryKeyHasOnlySubkeysAndNoValues(registry.CURRENT_USER, openPath, "command") {
		return false
	}
	if snap.ProgShellExist && !registryKeyHasOnlySubkeysAndNoValues(registry.CURRENT_USER, shellPath, "open") {
		return false
	}
	return registryKeyHasOnlyAllowedNames(registry.CURRENT_USER, progPath, []string{"", "URL Protocol"}, []string{"DefaultIcon", "shell"})
}

func (m schemeManager) capabilitiesRootIsOnlyOurs(scheme, appID, exe string, snap schemeCapabilitySnapshot) bool {
	capPath := m.capabilitiesPath(appID)
	appName := m.effectiveAppName(exe)
	if snap.AppName.Present && !isExactSZ(snap.AppName, appName) {
		return false
	}
	if snap.AppDesc.Present && !isExactSZ(snap.AppDesc, appName) {
		return false
	}
	if snap.AppIcon.Present && !isExactSZ(snap.AppIcon, `"`+exe+`",0`) {
		return false
	}
	if snap.RegAppValue.Present && !isExactSZ(snap.RegAppValue, capPath) {
		return false
	}
	return registryKeyHasOnlyAllowedNames(registry.CURRENT_USER, capPath,
		[]string{"ApplicationName", "ApplicationDescription", "ApplicationIcon"},
		[]string{"URLAssociations"})
}

func isExactSZ(val schemeRegValue, want string) bool {
	return val.Present && val.Type == registry.SZ && strings.EqualFold(val.asString(), want)
}

func registryKeyHasOnlyValuesAndNoSubkeys(root registry.Key, path string, allowedValues ...string) bool {
	return registryKeyHasOnlyAllowedNames(root, path, allowedValues, nil)
}

func registryKeyHasOnlySubkeysAndNoValues(root registry.Key, path string, allowedSubkeys ...string) bool {
	return registryKeyHasOnlyAllowedNames(root, path, nil, allowedSubkeys)
}

func registryKeyHasOnlyAllowedNames(root registry.Key, path string, allowedValues, allowedSubkeys []string) bool {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.READ)
	if err != nil {
		return false
	}
	defer key.Close()
	vals, err := key.ReadValueNames(-1)
	if err != nil {
		return false
	}
	for _, v := range vals {
		if !containsFold(allowedValues, v) {
			return false
		}
	}
	subs, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return false
	}
	for _, s := range subs {
		if !containsFold(allowedSubkeys, s) {
			return false
		}
	}
	return true
}

func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

func (m schemeManager) ensureCapability(scheme, appID, exe string) error {
	capPath := m.capabilitiesPath(appID)
	appName := m.effectiveAppName(exe)
	progPath := m.progIDClassPath(appID, scheme)
	// Only missing values are written, so an installer's or the user's own
	// ProgID, Capabilities and RegisteredApplications entries stay as they are.
	writes := []struct {
		path   string
		values [][2]string
	}{
		{progPath, [][2]string{{"", "URL:" + scheme}, {"URL Protocol", ""}}},
		{progPath + `\DefaultIcon`, [][2]string{{"", schemeIconValue(exe)}}},
		{progPath + `\shell\open\command`, [][2]string{{"", schemeCommandValue(exe)}}},
		{capPath, [][2]string{{"ApplicationName", appName}, {"ApplicationDescription", appName}, {"ApplicationIcon", schemeIconValue(exe)}}},
		{capPath + `\URLAssociations`, [][2]string{{scheme, m.progID(appID, scheme)}}},
		{m.registeredApplicationsPath(), [][2]string{{appID, capPath}}},
	}
	var change registryChange
	for _, write := range writes {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, write.path, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			change.note(false, fmt.Errorf("windows: register URL scheme %s: %s: %w", scheme, write.path, err))
			break
		}
		for _, value := range write.values {
			changed, err := setStringIfAbsent(key, value[0], value[1])
			if err != nil {
				err = fmt.Errorf("windows: register URL scheme %s: %s\\%s: %w", scheme, write.path, value[0], err)
			}
			change.note(changed, err)
		}
		key.Close()
		if change.err != nil {
			break
		}
	}
	if change.changed && m.notify != nil {
		m.notify()
	}
	return change.err
}

// schemeCommandValue is the open command Viva writes for exe; release treats a
// command as its own only when it matches this exactly.
func schemeCommandValue(exe string) string { return `"` + exe + `" "%1"` }

func schemeIconValue(exe string) string { return `"` + exe + `",0` }

func (m schemeManager) removeCapability(scheme, appID, exe string, snap schemeCapabilitySnapshot) (bool, error) {
	root := registry.CURRENT_USER
	progID := m.progID(appID, scheme)
	progPath := m.progIDClassPath(appID, scheme)
	iconPath := progPath + `\DefaultIcon`
	shellPath := progPath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`
	appPath := m.softwarePrefix + `\` + appID
	capPath := m.capabilitiesPath(appID)
	urlAssocPath := capPath + `\URLAssociations`
	regAppsPath := m.registeredApplicationsPath()
	appName := m.effectiveAppName(exe)
	var change registryChange

	// ensureCapability only fills gaps. It never owns a pre-existing value.
	putBack := func(path, name string, prior schemeRegValue, ours string) {
		if !prior.Present {
			change.note(deleteValueIfExactSZ(root, path, name, ours))
		}
	}
	prune := func(path string, existed bool) {
		if !existed {
			change.note(deleteKeyIfEmpty(root, path))
		}
	}

	if !snap.Recorded {
		snap = schemeCapabilitySnapshot{}
	}
	putBack(urlAssocPath, scheme, snap.URLAssocValue, progID)
	prune(urlAssocPath, snap.URLAssocExisted)
	putBack(cmdPath, "", snap.ProgCmdDefault, schemeCommandValue(exe))
	prune(cmdPath, snap.ProgCmdExist)
	prune(openPath, snap.ProgOpenExist)
	prune(shellPath, snap.ProgShellExist)
	putBack(iconPath, "", snap.ProgIconDefault, schemeIconValue(exe))
	prune(iconPath, snap.ProgIconExisted)
	// A key someone else has since put subkeys under is in use: its values stay.
	if snap.ProgBaseExisted || !registryKeyHasSubkeys(root, progPath) {
		putBack(progPath, "", snap.ProgDefault, "URL:"+scheme)
		putBack(progPath, "URL Protocol", snap.ProgURLProtocol, "")
		prune(progPath, snap.ProgBaseExisted)
	}
	if snap.CapKeyExisted || !registryKeyHasSubkeys(root, capPath) {
		putBack(capPath, "ApplicationName", snap.AppName, appName)
		putBack(capPath, "ApplicationDescription", snap.AppDesc, appName)
		putBack(capPath, "ApplicationIcon", snap.AppIcon, schemeIconValue(exe))
		prune(capPath, snap.CapKeyExisted)
		prune(appPath, snap.AppKeyExisted)
	}
	if !snap.RegAppValue.Present && !registryKeyExists(root, capPath) {
		change.note(deleteValueIfExactSZ(root, regAppsPath, appID, capPath))
	}
	return change.changed, change.err
}

func (m schemeManager) userChoiceProgID(scheme string) string {
	for _, sub := range []string{`UserChoiceLatest\ProgId`, `UserChoice`} {
		if val := readRegistryRawValue(registry.CURRENT_USER, m.urlAssocPrefix+`\`+scheme+`\`+sub, "ProgId"); val.Present {
			if progID := val.asString(); progID != "" {
				return progID
			}
		}
	}
	return ""
}

func readRegistryRawValue(root registry.Key, path, name string) schemeRegValue {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return schemeRegValue{}
	}
	defer key.Close()
	n, valType, err := key.GetValue(name, nil)
	if err != nil {
		return schemeRegValue{}
	}
	var data []byte
	if n > 0 {
		data = make([]byte, n)
		n2, vt2, err := key.GetValue(name, data)
		if err != nil {
			return schemeRegValue{}
		}
		valType = vt2
		data = data[:n2]
	}
	return schemeRegValue{Present: true, Type: valType, Data: data}
}

func writeRegistryRawValue(key registry.Key, name string, prior schemeRegValue) error {
	if !prior.Present {
		err := key.DeleteValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	var valName *uint16
	if name != "" {
		var err error
		valName, err = syscall.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
	}
	var dataPtr uintptr
	if len(prior.Data) > 0 {
		dataPtr = uintptr(unsafe.Pointer(&prior.Data[0]))
	}
	r1, _, _ := regSetValueEx.Call(uintptr(key), uintptr(unsafe.Pointer(valName)), 0, uintptr(prior.Type), dataPtr, uintptr(len(prior.Data)))
	runtime.KeepAlive(valName)
	runtime.KeepAlive(prior.Data)
	if r1 != 0 {
		return syscall.Errno(r1)
	}
	return nil
}

func registryKeyExists(root registry.Key, path string) bool {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	key.Close()
	return true
}

func registryKeyHasSubkeys(root registry.Key, path string) bool {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.READ)
	if err != nil {
		return false
	}
	defer key.Close()
	subs, err := key.ReadSubKeyNames(-1)
	return err == nil && len(subs) > 0
}

func isRegistryKeyEmptyOfValuesAndSubkeys(root registry.Key, path string) bool {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.READ)
	if err != nil {
		return false
	}
	defer key.Close()
	subs, subErr := key.ReadSubKeyNames(-1)
	vals, valErr := key.ReadValueNames(-1)
	return subErr == nil && len(subs) == 0 && valErr == nil && len(vals) == 0
}

// registryChange collects whether a run of registry edits changed anything and
// every error they returned, so one failure neither hides nor stops the rest.
type registryChange struct {
	changed bool
	err     error
}

func (c *registryChange) note(changed bool, err error) {
	c.changed = c.changed || changed
	c.err = errors.Join(c.err, err)
}

func setStringIfAbsent(key registry.Key, name, want string) (bool, error) {
	_, _, err := key.GetValue(name, nil)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	if err := key.SetStringValue(name, want); err != nil {
		return false, err
	}
	return true, nil
}

func restoreRawValueChanged(root registry.Key, path, name string, want schemeRegValue) (bool, error) {
	if readRegistryRawValue(root, path, name).equals(want) {
		return false, nil
	}
	if !want.Present {
		return deleteValueIfPresent(root, path, name)
	}
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	if err := writeRegistryRawValue(key, name, want); err != nil {
		return false, err
	}
	return true, nil
}

func deleteValueIfPresent(root registry.Key, path, name string) (bool, error) {
	key, err := registry.OpenKey(root, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	err = key.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func deleteValueIfExactSZ(root registry.Key, path, name, want string) (bool, error) {
	if !isExactSZ(readRegistryRawValue(root, path, name), want) {
		return false, nil
	}
	return deleteValueIfPresent(root, path, name)
}

// Restore or remove only a value still owned by this claim.
func restoreSchemeValue(root registry.Key, path, name string, prior schemeRegValue, ours string) (bool, error) {
	if !isExactSZ(readRegistryRawValue(root, path, name), ours) {
		return false, nil
	}
	return restoreRawValueChanged(root, path, name, prior)
}

func deleteKeyIfEmpty(root registry.Key, path string) (bool, error) {
	if !isRegistryKeyEmptyOfValuesAndSubkeys(root, path) {
		return false, nil
	}
	err := registry.DeleteKey(root, path)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func readExecutableProductName(exe string) string {
	if exe == "" {
		return ""
	}
	pathPtr, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return ""
	}
	if getFileVersionSizeW.Find() != nil || getFileVersionInfoW.Find() != nil || verQueryValueW.Find() != nil {
		return ""
	}
	var handle uint32
	size, _, _ := getFileVersionSizeW.Call(uintptr(unsafe.Pointer(pathPtr)), uintptr(unsafe.Pointer(&handle)))
	if size == 0 {
		return ""
	}
	block := make([]byte, size)
	ok, _, _ := getFileVersionInfoW.Call(uintptr(unsafe.Pointer(pathPtr)), 0, size, uintptr(unsafe.Pointer(&block[0])))
	if ok == 0 {
		return ""
	}
	base := uintptr(unsafe.Pointer(&block[0]))
	var subBlocks []string
	transPath, _ := syscall.UTF16PtrFromString(`\VarFileInfo\Translation`)
	var transPtr uintptr
	var transLen uint32
	ok, _, _ = verQueryValueW.Call(base, uintptr(unsafe.Pointer(transPath)), uintptr(unsafe.Pointer(&transPtr)), uintptr(unsafe.Pointer(&transLen)))
	if ok != 0 && len(block) >= 4 && transPtr >= base && transLen >= 4 && transPtr-base <= uintptr(len(block)-4) {
		off := int(transPtr - base)
		lang := binary.LittleEndian.Uint16(block[off : off+2])
		cp := binary.LittleEndian.Uint16(block[off+2 : off+4])
		subBlocks = append(subBlocks, fmt.Sprintf(`\StringFileInfo\%04x%04x\ProductName`, lang, cp))
	}
	subBlocks = append(subBlocks, `\StringFileInfo\040904b0\ProductName`)
	for _, sub := range subBlocks {
		subPtr, err := syscall.UTF16PtrFromString(sub)
		if err != nil {
			continue
		}
		var valPtr uintptr
		var valLen uint32
		ok, _, _ = verQueryValueW.Call(base, uintptr(unsafe.Pointer(subPtr)), uintptr(unsafe.Pointer(&valPtr)), uintptr(unsafe.Pointer(&valLen)))
		if ok != 0 && valPtr >= base && valLen > 0 {
			off := valPtr - base
			if off < uintptr(len(block)) {
				availUnits := (len(block) - int(off)) / 2
				n := min(int(valLen), availUnits)
				if n > 0 {
					units := make([]uint16, n)
					for i := range units {
						units[i] = binary.LittleEndian.Uint16(block[int(off)+i*2 : int(off)+i*2+2])
					}
					if name := strings.TrimSpace(syscall.UTF16ToString(units)); name != "" {
						runtime.KeepAlive(block)
						return name
					}
				}
			}
		}
	}
	runtime.KeepAlive(block)
	return ""
}

func sameExecutable(path string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return sameExecutablePath(exe, path)
}

func sameExecutablePath(exe, path string) bool {
	if path == "" || exe == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(path), filepath.Clean(exe))
}

func isOpenWithExecutable(path string) bool {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return false
	}
	return strings.EqualFold(filepath.Base(trimmed), "OpenWith.exe")
}

func commandExecutable(command string) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, `"`) {
		if end := strings.IndexByte(trimmed[1:], '"'); end >= 0 {
			return trimmed[1 : 1+end]
		}
		return strings.Trim(trimmed, `"`)
	}
	lower := strings.ToLower(trimmed)
	if idx := strings.Index(lower, ".exe"); idx >= 0 {
		end := idx + len(".exe")
		if end == len(trimmed) || trimmed[end] == ' ' || trimmed[end] == '\t' {
			return trimmed[:end]
		}
	}
	if sp := strings.IndexAny(trimmed, " \t"); sp >= 0 {
		return trimmed[:sp]
	}
	return trimmed
}
