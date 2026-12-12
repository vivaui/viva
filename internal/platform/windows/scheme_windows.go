//go:build windows

package windows

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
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
	schemeAssociationTag  = "viva-win-assoc:"
	shcneAssocChangedFlag = uintptr(0x08000000)
	shcnfIDListFlag       = uintptr(0x0000)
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
	sum := sha256.Sum256([]byte(strings.ToLower(clean)))
	return "viva." + token + "." + hex.EncodeToString(sum[:4])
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

func decodeSchemeAssociation(previous string) (schemeAssociation, bool) {
	if !strings.HasPrefix(previous, schemeAssociationTag) {
		return schemeAssociation{}, false
	}
	var assoc schemeAssociation
	if err := json.Unmarshal([]byte(strings.TrimPrefix(previous, schemeAssociationTag)), &assoc); err != nil {
		return schemeAssociation{}, false
	}
	if assoc.Version != 1 {
		return schemeAssociation{}, false
	}
	return assoc, true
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
	if hkcu.CmdExisted && commandReferencesExe(hkcu.CmdDefault.asString(), exe) {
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
	if err := m.writeSchemeCommand(scheme, exe); err != nil {
		m.restoreSchemeClass(scheme, snap)
		return err
	}
	_, thisApp, routeErr := m.lookupRoute(scheme, exe)
	if routeErr != nil {
		m.restoreSchemeClass(scheme, snap)
		return routeErr
	}
	if thisApp {
		return nil
	}
	m.restoreSchemeClass(scheme, snap)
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
	id := m.effectiveAppID(exe)
	assoc, hasAssoc := decodeSchemeAssociation(previous)
	userChoiceIsOurs := id != "" && strings.EqualFold(m.userChoiceProgID(scheme), m.progID(id, scheme))
	changed := false
	if !userChoiceIsOurs && id != "" {
		if m.removeCapability(scheme, id, exe, assoc.Capability) {
			changed = true
		}
	}

	_, thisApp, routeErr := m.lookupRoute(scheme, exe)
	if routeErr != nil {
		return routeErr
	}
	hkcu := m.snapshotSchemeClass(scheme)
	hkcuIsOurs := hkcu.CmdExisted && commandReferencesExe(hkcu.CmdDefault.asString(), exe)

	if previous == "" {
		if !thisApp && !hkcuIsOurs {
			if changed && m.notify != nil {
				m.notify()
			}
			return nil
		}
		if hkcuIsOurs || !userChoiceIsOurs {
			m.restoreSchemeClass(scheme, schemeClassSnapshot{})
			changed = true
		}
		if changed && m.notify != nil {
			m.notify()
		}
		return nil
	}

	if hasAssoc {
		if isOpenWithExecutable(assoc.Handler) || isOpenWithExecutable(commandExecutable(assoc.HKCU.CmdDefault.asString())) {
			// Guard against poisoned chooser snapshots while keeping capability snapshot.
			assoc.Handler = ""
			assoc.UserChoice = ""
			assoc.HKCU = schemeClassSnapshot{}
		}
		if userChoiceIsOurs {
			// Windows routes through our ProgID via UserChoice; preserve the ProgID
			// and clear only our own stale HKCU override if one was left behind.
			if hkcuIsOurs {
				m.restoreSchemeClass(scheme, assoc.HKCU)
				changed = true
			}
			if changed && m.notify != nil {
				m.notify()
			}
			return nil
		}
		if !thisApp && !hkcuIsOurs && hkcu.BaseExisted {
			// Another application already owns HKCU; do not overwrite it with an older snapshot.
			if changed && m.notify != nil {
				m.notify()
			}
			return nil
		}
		if !hkcu.equals(assoc.HKCU) {
			m.restoreSchemeClass(scheme, assoc.HKCU)
			changed = true
		}
		if changed && m.notify != nil {
			m.notify()
		}
		return nil
	}

	// Legacy plain-path previous handler.
	if sameExecutablePath(exe, previous) || isOpenWithExecutable(previous) {
		if (thisApp || hkcuIsOurs) && (!userChoiceIsOurs || hkcuIsOurs) {
			m.restoreSchemeClass(scheme, schemeClassSnapshot{})
			changed = true
		}
		if changed && m.notify != nil {
			m.notify()
		}
		return nil
	}
	if !userChoiceIsOurs && (thisApp || hkcuIsOurs || !hkcu.BaseExisted) {
		if err := m.writeSchemeCommand(scheme, previous); err != nil {
			return err
		}
		changed = true
	}
	if changed && m.notify != nil {
		m.notify()
	}
	return nil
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

// restoreSchemeClass restores only the keys and values touched by writeSchemeCommand
// in bottom-up order, preserving pre-existing sibling verbs, other values, and
// exact registry value types.
func (m schemeManager) restoreSchemeClass(scheme string, snap schemeClassSnapshot) {
	basePath := m.schemeClassPath(scheme)
	shellPath := basePath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`

	if snap.CmdExisted {
		if key, _, err := registry.CreateKey(registry.CURRENT_USER, cmdPath, registry.SET_VALUE); err == nil {
			_ = writeRegistryRawValue(key, "", snap.CmdDefault)
			key.Close()
		}
	} else {
		if key, err := registry.OpenKey(registry.CURRENT_USER, cmdPath, registry.SET_VALUE); err == nil {
			_ = key.DeleteValue("")
			key.Close()
		}
		_ = registry.DeleteKey(registry.CURRENT_USER, cmdPath)
	}

	if !snap.OpenExisted {
		_ = registry.DeleteKey(registry.CURRENT_USER, openPath)
	}
	if !snap.ShellExisted {
		_ = registry.DeleteKey(registry.CURRENT_USER, shellPath)
	}

	if snap.BaseExisted {
		if key, _, err := registry.CreateKey(registry.CURRENT_USER, basePath, registry.SET_VALUE); err == nil {
			_ = writeRegistryRawValue(key, "", snap.BaseDefault)
			_ = writeRegistryRawValue(key, "URL Protocol", snap.URLProtocol)
			key.Close()
		}
	} else {
		if key, err := registry.OpenKey(registry.CURRENT_USER, basePath, registry.SET_VALUE); err == nil {
			_ = key.DeleteValue("")
			_ = key.DeleteValue("URL Protocol")
			key.Close()
		}
		_ = registry.DeleteKey(registry.CURRENT_USER, basePath)
	}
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
	progID := m.progID(appID, scheme)
	progPath := m.progIDClassPath(appID, scheme)
	changed := false

	// Only populate missing values so pre-existing installer or user-customized
	// ProgID, Capabilities, and RegisteredApplications entries are preserved.
	progKey, _, err := registry.CreateKey(registry.CURRENT_USER, progPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	if setStringIfAbsent(progKey, "", "URL:"+scheme) {
		changed = true
	}
	if setStringIfAbsent(progKey, "URL Protocol", "") {
		changed = true
	}
	progKey.Close()

	if iconKey, _, err := registry.CreateKey(registry.CURRENT_USER, progPath+`\DefaultIcon`, registry.QUERY_VALUE|registry.SET_VALUE); err == nil {
		if setStringIfAbsent(iconKey, "", `"`+exe+`",0`) {
			changed = true
		}
		iconKey.Close()
	}

	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, progPath+`\shell\open\command`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	if setStringIfAbsent(cmdKey, "", `"`+exe+`" "%1"`) {
		changed = true
	}
	cmdKey.Close()

	capPath := m.capabilitiesPath(appID)
	capKey, _, err := registry.CreateKey(registry.CURRENT_USER, capPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	appName := m.effectiveAppName(exe)
	if setStringIfAbsent(capKey, "ApplicationName", appName) {
		changed = true
	}
	if setStringIfAbsent(capKey, "ApplicationDescription", appName) {
		changed = true
	}
	if setStringIfAbsent(capKey, "ApplicationIcon", `"`+exe+`",0`) {
		changed = true
	}
	capKey.Close()

	urlAssocKey, _, err := registry.CreateKey(registry.CURRENT_USER, capPath+`\URLAssociations`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	if setStringIfAbsent(urlAssocKey, scheme, progID) {
		changed = true
	}
	urlAssocKey.Close()

	regAppsKey, _, err := registry.CreateKey(registry.CURRENT_USER, m.registeredApplicationsPath(), registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	if setStringIfAbsent(regAppsKey, appID, capPath) {
		changed = true
	}
	regAppsKey.Close()

	if changed && m.notify != nil {
		m.notify()
	}
	return nil
}

func (m schemeManager) removeCapability(scheme, appID, exe string, snap schemeCapabilitySnapshot) bool {
	changed := false
	progID := m.progID(appID, scheme)
	progPath := m.progIDClassPath(appID, scheme)
	iconPath := progPath + `\DefaultIcon`
	shellPath := progPath + `\shell`
	openPath := shellPath + `\open`
	cmdPath := openPath + `\command`
	appPath := m.softwarePrefix + `\` + appID
	capPath := m.capabilitiesPath(appID)
	urlAssocPath := capPath + `\URLAssociations`

	if snap.Recorded {
		if snap.URLAssocExisted {
			if restoreRawValueChanged(registry.CURRENT_USER, urlAssocPath, scheme, snap.URLAssocValue) {
				changed = true
			}
		} else {
			if deleteValueIfPresent(registry.CURRENT_USER, urlAssocPath, scheme) {
				changed = true
			}
			if deleteKeyIfEmpty(registry.CURRENT_USER, urlAssocPath) {
				changed = true
			}
		}

		if snap.ProgCmdExist {
			if restoreRawValueChanged(registry.CURRENT_USER, cmdPath, "", snap.ProgCmdDefault) {
				changed = true
			}
		} else {
			if deleteValueIfPresent(registry.CURRENT_USER, cmdPath, "") {
				changed = true
			}
			if deleteKeyIfEmpty(registry.CURRENT_USER, cmdPath) {
				changed = true
			}
		}
		if !snap.ProgOpenExist && deleteKeyIfEmpty(registry.CURRENT_USER, openPath) {
			changed = true
		}
		if !snap.ProgShellExist && deleteKeyIfEmpty(registry.CURRENT_USER, shellPath) {
			changed = true
		}
		if snap.ProgIconExisted {
			if restoreRawValueChanged(registry.CURRENT_USER, iconPath, "", snap.ProgIconDefault) {
				changed = true
			}
		} else {
			if deleteValueIfPresent(registry.CURRENT_USER, iconPath, "") {
				changed = true
			}
			if deleteKeyIfEmpty(registry.CURRENT_USER, iconPath) {
				changed = true
			}
		}
		if snap.ProgBaseExisted {
			if restoreRawValueChanged(registry.CURRENT_USER, progPath, "", snap.ProgDefault) {
				changed = true
			}
			if restoreRawValueChanged(registry.CURRENT_USER, progPath, "URL Protocol", snap.ProgURLProtocol) {
				changed = true
			}
		} else {
			if deleteValueIfPresent(registry.CURRENT_USER, progPath, "") {
				changed = true
			}
			if deleteValueIfPresent(registry.CURRENT_USER, progPath, "URL Protocol") {
				changed = true
			}
			if deleteKeyIfEmpty(registry.CURRENT_USER, progPath) {
				changed = true
			}
		}

		if snap.CapKeyExisted {
			if restoreRawValueChanged(registry.CURRENT_USER, capPath, "ApplicationName", snap.AppName) {
				changed = true
			}
			if restoreRawValueChanged(registry.CURRENT_USER, capPath, "ApplicationDescription", snap.AppDesc) {
				changed = true
			}
			if restoreRawValueChanged(registry.CURRENT_USER, capPath, "ApplicationIcon", snap.AppIcon) {
				changed = true
			}
		} else if !registryKeyHasSubkeys(registry.CURRENT_USER, capPath) {
			if deleteValueIfPresent(registry.CURRENT_USER, capPath, "ApplicationName") {
				changed = true
			}
			if deleteValueIfPresent(registry.CURRENT_USER, capPath, "ApplicationDescription") {
				changed = true
			}
			if deleteValueIfPresent(registry.CURRENT_USER, capPath, "ApplicationIcon") {
				changed = true
			}
			if deleteKeyIfEmpty(registry.CURRENT_USER, capPath) {
				changed = true
			}
			if !snap.AppKeyExisted && deleteKeyIfEmpty(registry.CURRENT_USER, appPath) {
				changed = true
			}
		}

		if snap.RegAppValue.Present {
			if restoreRawValueChanged(registry.CURRENT_USER, m.registeredApplicationsPath(), appID, snap.RegAppValue) {
				changed = true
			}
		} else if !registryKeyExists(registry.CURRENT_USER, capPath) {
			if deleteValueIfPresent(registry.CURRENT_USER, m.registeredApplicationsPath(), appID) {
				changed = true
			}
		}
		return changed
	}

	// No prior snapshot (for example release with empty previous): remove only
	// values matching Viva's generated registration and prune only empty keys.
	if deleteValueIfExactSZ(registry.CURRENT_USER, urlAssocPath, scheme, progID) {
		changed = true
	}
	if deleteKeyIfEmpty(registry.CURRENT_USER, urlAssocPath) {
		changed = true
	}
	if deleteValueIfExactSZ(registry.CURRENT_USER, cmdPath, "", `"`+exe+`" "%1"`) {
		changed = true
	}
	if deleteKeyIfEmpty(registry.CURRENT_USER, cmdPath) {
		changed = true
	}
	if deleteKeyIfEmpty(registry.CURRENT_USER, openPath) {
		changed = true
	}
	if deleteKeyIfEmpty(registry.CURRENT_USER, shellPath) {
		changed = true
	}
	if deleteValueIfExactSZ(registry.CURRENT_USER, iconPath, "", `"`+exe+`",0`) {
		changed = true
	}
	if deleteKeyIfEmpty(registry.CURRENT_USER, iconPath) {
		changed = true
	}
	if !registryKeyHasSubkeys(registry.CURRENT_USER, progPath) {
		if deleteValueIfExactSZ(registry.CURRENT_USER, progPath, "", "URL:"+scheme) {
			changed = true
		}
		if deleteValueIfExactSZ(registry.CURRENT_USER, progPath, "URL Protocol", "") {
			changed = true
		}
		if deleteKeyIfEmpty(registry.CURRENT_USER, progPath) {
			changed = true
		}
	}
	if !registryKeyHasSubkeys(registry.CURRENT_USER, capPath) {
		appName := m.effectiveAppName(exe)
		if deleteValueIfExactSZ(registry.CURRENT_USER, capPath, "ApplicationName", appName) {
			changed = true
		}
		if deleteValueIfExactSZ(registry.CURRENT_USER, capPath, "ApplicationDescription", appName) {
			changed = true
		}
		if deleteValueIfExactSZ(registry.CURRENT_USER, capPath, "ApplicationIcon", `"`+exe+`",0`) {
			changed = true
		}
		if deleteKeyIfEmpty(registry.CURRENT_USER, capPath) {
			changed = true
		}
		if deleteKeyIfEmpty(registry.CURRENT_USER, appPath) {
			changed = true
		}
		if !registryKeyExists(registry.CURRENT_USER, capPath) &&
			deleteValueIfExactSZ(registry.CURRENT_USER, m.registeredApplicationsPath(), appID, capPath) {
			changed = true
		}
	}
	return changed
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

func setStringIfAbsent(key registry.Key, name, want string) bool {
	if _, _, err := key.GetValue(name, nil); err == nil {
		return false
	}
	return key.SetStringValue(name, want) == nil
}

func restoreRawValueChanged(root registry.Key, path, name string, want schemeRegValue) bool {
	cur := readRegistryRawValue(root, path, name)
	if cur.equals(want) {
		return false
	}
	if !want.Present {
		return deleteValueIfPresent(root, path, name)
	}
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	return writeRegistryRawValue(key, name, want) == nil
}

func deleteValueIfPresent(root registry.Key, path, name string) bool {
	key, err := registry.OpenKey(root, path, registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	return key.DeleteValue(name) == nil
}

func deleteValueIfExactSZ(root registry.Key, path, name, want string) bool {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	existing, valType, err := key.GetStringValue(name)
	if err != nil || valType != registry.SZ || !strings.EqualFold(existing, want) {
		return false
	}
	return key.DeleteValue(name) == nil
}

func deleteKeyIfEmpty(root registry.Key, path string) bool {
	if !isRegistryKeyEmptyOfValuesAndSubkeys(root, path) {
		return false
	}
	return registry.DeleteKey(root, path) == nil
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

func commandReferencesExe(command, exe string) bool {
	cmdExe := commandExecutable(command)
	if cmdExe == "" || exe == "" {
		return false
	}
	if sameExecutablePath(exe, cmdExe) {
		return true
	}
	if expanded, err := registry.ExpandString(cmdExe); err == nil && sameExecutablePath(exe, expanded) {
		return true
	}
	return false
}
