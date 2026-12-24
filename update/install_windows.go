//go:build windows

package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Windows installs the NSIS setup program the feed lists. The download's size
// and SHA-256 already match the feed, and the feed's Ed25519 signature is the
// trust anchor; Authenticode adds the publisher check when the installer is
// signed, and a signature that exists but does not verify is refused.

// authenticodeState is what WinVerifyTrust found for a file.
type authenticodeState int

const (
	// authenticodeUnknown means the check did not complete.
	authenticodeUnknown authenticodeState = iota
	// authenticodeTrusted means the file carries a signature Windows trusts.
	authenticodeTrusted
	// authenticodeUnsigned means the file carries no Authenticode signature.
	// Install accepts it because the feed's signature already authenticated it.
	authenticodeUnsigned
)

// winTrustFileInfo is WINTRUST_FILE_INFO from wintrust.h. Go inserts the same
// padding the C compiler does when fields are declared in this order.
type winTrustFileInfo struct {
	cbStruct     uint32
	filePath     *uint16
	fileHandle   syscall.Handle
	knownSubject *syscall.GUID
}

// winTrustData is WINTRUST_DATA from wintrust.h. pFile is the union member
// WTD_CHOICE_FILE selects; the other union members are never used here.
type winTrustData struct {
	cbStruct           uint32
	policyCallbackData uintptr
	sipClientData      uintptr
	uiChoice           uint32
	revocationChecks   uint32
	unionChoice        uint32
	pFile              *winTrustFileInfo
	stateAction        uint32
	stateData          syscall.Handle
	urlReference       *uint16
	providerFlags      uint32
	uiContext          uint32
	signatureSettings  uintptr
}

const (
	// winTrustUIChoiceNone asks WinVerifyTrust not to show a user interface.
	winTrustUIChoiceNone = 2
	// winTrustRevocationCheckNone skips revocation checks, which need a network
	// and would make an offline install fail.
	winTrustRevocationCheckNone = 0
	// winTrustUnionChoiceFile verifies the signature embedded in a file.
	winTrustUnionChoiceFile = 1
	// winTrustStateActionVerify asks WinVerifyTrust to verify the file.
	winTrustStateActionVerify = 1
	// winTrustStateActionClose releases the state a verify call allocated.
	winTrustStateActionClose = 2

	// trustENoSignature reports that a file has no signature at all.
	trustENoSignature = 0x800B0100
	// trustESubjectFormUnknown reports a file whose form has no signature.
	trustESubjectFormUnknown = 0x800B0003
	// trustEProviderUnknown reports that no trust provider handled the file.
	trustEProviderUnknown = 0x800B0001
)

// winTrustActionGenericVerifyV2 is WINTRUST_ACTION_GENERIC_VERIFY_V2, the
// action that checks an Authenticode signature.
var winTrustActionGenericVerifyV2 = syscall.GUID{
	Data1: 0x00AAC56B,
	Data2: 0xCD44,
	Data3: 0x11D0,
	Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE},
}

var (
	winTrustDLL        = syscall.NewLazyDLL("wintrust.dll")
	winVerifyTrustProc = winTrustDLL.NewProc("WinVerifyTrust")
)

// install runs the NSIS installer after this process exits and then starts the
// installed program. It returns only after quit, so the helper can wait for
// this process to end before it replaces the running executable.
func install(options InstallOptions, quit func()) error {
	if options.Payload != "" {
		return installPayload(options, quit)
	}
	if options.Asset.Format != FormatNSIS {
		return fmt.Errorf("%w: windows needs an NSIS installer, not %q", ErrManifest, options.Asset.Format)
	}
	info, err := os.Stat(options.Artifact)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s is not a regular file", ErrManifest, options.Artifact)
	}
	if !strings.EqualFold(filepath.Ext(options.Artifact), ".exe") {
		return fmt.Errorf("%w: %s is not an .exe installer", ErrManifest, options.Artifact)
	}
	installer, err := filepath.Abs(options.Artifact)
	if err != nil {
		return fmt.Errorf("update: resolve %s: %w", options.Artifact, err)
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("update: locate the running program: %w", err)
	}
	if executable, err = filepath.Abs(executable); err != nil {
		return fmt.Errorf("update: resolve %s: %w", executable, err)
	}

	options.report("verifying installer")
	if _, err := verifyAuthenticode(installer); err != nil {
		return fmt.Errorf("%w: %w", ErrUntrusted, err)
	}
	options.report("checking install directory")
	if err := checkWritable(filepath.Dir(executable)); err != nil {
		return err
	}
	options.report("starting installer")
	if err := startHelper(helperJob{Installer: installer, Args: options.Args}, executable); err != nil {
		return fmt.Errorf("update: start the installer helper: %w", err)
	}
	quit()
	return nil
}

// installPayload replaces the application's files from a staged payload: the
// executable and the folders beside it that a patch wrote. The installer and
// its uninstaller are not run, so shortcuts and the other registry entries the
// installer owns stay as they are; only its Add or Remove Programs entry is
// brought up to date with the new version. A writable install directory is
// required; a machine-wide installation under Program Files is refused before
// anything changes.
func installPayload(options InstallOptions, quit func()) error {
	payload, err := filepath.Abs(options.Payload)
	if err != nil {
		return fmt.Errorf("update: resolve %s: %w", options.Payload, err)
	}
	info, err := os.Stat(payload)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrManifest, options.Payload)
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("update: locate the running program: %w", err)
	}
	if executable, err = filepath.Abs(executable); err != nil {
		return fmt.Errorf("update: resolve %s: %w", executable, err)
	}
	installDir := filepath.Dir(executable)
	if info, err := os.Lstat(filepath.Join(payload, filepath.Base(executable))); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: the payload does not hold %s", ErrManifest, filepath.Base(executable))
	}
	options.report("checking install directory")
	if err := checkWritable(installDir); err != nil {
		return err
	}
	// The helper reads the payload only after this process has exited, and the
	// caller may delete its payload as soon as quit is called, as it may on the
	// other platforms. The helper reads a copy of its own instead and deletes
	// it when it is done, whether the update worked or not.
	options.report("staging")
	staged, err := stagePayloadDir(payload)
	if err != nil {
		return fmt.Errorf("update: staging the payload: %w", err)
	}
	options.report("replacing")
	if err := startPayload(helperJob{Payload: staged, Version: options.Version, Args: options.Args}, executable); err != nil {
		_ = os.RemoveAll(staged)
		return fmt.Errorf("update: start the update helper: %w", err)
	}
	quit()
	return nil
}

// stagePayloadDir copies payload into a new temporary directory, which the update
// helper owns from then on, and returns that directory.
func stagePayloadDir(payload string) (string, error) {
	staged, err := os.MkdirTemp("", "viva-update-payload-")
	if err != nil {
		return "", err
	}
	if err := copyTree(payload, staged); err != nil {
		_ = os.RemoveAll(staged)
		return "", err
	}
	return staged, nil
}

// startPayload starts the update helper; a test replaces it.
var startPayload = startHelper

// verifyAuthenticode reports whether path is signed and trusted, unsigned, or
// could not be verified. Only the last case is an error; an unsigned installer
// is allowed because the feed's Ed25519 signature authenticated its bytes.
func verifyAuthenticode(path string) (authenticodeState, error) {
	filePath, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return authenticodeUnknown, err
	}
	file := winTrustFileInfo{
		cbStruct: uint32(unsafe.Sizeof(winTrustFileInfo{})),
		filePath: filePath,
	}
	data := winTrustData{
		cbStruct:         uint32(unsafe.Sizeof(winTrustData{})),
		uiChoice:         winTrustUIChoiceNone,
		revocationChecks: winTrustRevocationCheckNone,
		unionChoice:      winTrustUnionChoiceFile,
		pFile:            &file,
		stateAction:      winTrustStateActionVerify,
	}
	if err := winVerifyTrustProc.Find(); err != nil {
		return authenticodeUnknown, fmt.Errorf("load wintrust.dll: %w", err)
	}
	action := winTrustActionGenericVerifyV2
	result, _, _ := winVerifyTrustProc.Call(
		0,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&data)),
	)
	// Release the state data the verify call may have allocated.
	data.stateAction = winTrustStateActionClose
	_, _, _ = winVerifyTrustProc.Call(
		0,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&data)),
	)
	switch uint32(result) {
	case 0:
		return authenticodeTrusted, nil
	case trustENoSignature, trustESubjectFormUnknown, trustEProviderUnknown:
		return authenticodeUnsigned, nil
	default:
		return authenticodeUnknown, fmt.Errorf("WinVerifyTrust returned 0x%08X", uint32(result))
	}
}

// checkWritable proves directory can be written by creating a file in it and
// removing it again. The installer runs after this process has quit, so a
// directory it cannot write must be reported before anything changes.
func checkWritable(directory string) error {
	name := filepath.Join(directory, fmt.Sprintf(".viva-update-%d-%d.tmp", os.Getpid(), time.Now().UnixNano()))
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %s is not writable: %w", ErrNotWritable, directory, err)
	}
	closeErr := file.Close()
	removeErr := os.Remove(name)
	if closeErr != nil {
		return fmt.Errorf("%w: %s is not writable: %w", ErrNotWritable, directory, closeErr)
	}
	if removeErr != nil {
		return fmt.Errorf("%w: %s is not writable: %w", ErrNotWritable, directory, removeErr)
	}
	return nil
}
