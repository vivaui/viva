package winpkg

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/vivaui/viva/internal/packageversion"
)

// Installation scopes.
const (
	ScopeUser    = "user"
	ScopeMachine = "machine"
)

// Script is what the installer script is made from.
type Script struct {
	// Name is the display name; it names the install directory and the Start
	// Menu shortcut.
	Name    string
	Version string
	// Publisher defaults to Name.
	Publisher string
	// URL is the application's web page; empty leaves it out.
	URL string
	// ID is the reverse-DNS identifier; it names the uninstall registry key.
	ID string
	// Scope is ScopeUser (the default) or ScopeMachine.
	Scope string
	// Executable is the file name of the program once installed, ending .exe.
	Executable string
	// Program is the path of the built program the installer embeds.
	Program string
	// Icon is the path of an .ico file, or empty for none.
	Icon string
	// Output is the path of the installer to write.
	Output string
	// Arch is "amd64" or "arm64".
	Arch string
	// URLSchemes are the link schemes the program opens; the installer registers
	// each as a protocol that starts the program with the link as its argument.
	URLSchemes []string
	// FileTypes are the document types the program opens; the installer offers
	// the program for their extensions under "Open with", and passes the file's
	// path as the argument.
	FileTypes []FileType
	// Files are shipped beside the program: native runtimes and helpers the
	// program loads at runtime. They are installed under Destination and removed
	// with the program.
	Files []ExtraFile
	// Windows is the oldest Windows the program loads on, as ProgramWindows
	// reads it. The installer refuses an older system, and never one before
	// MinimumWindows; the zero value asks for MinimumWindows.
	Windows WindowsVersion
}

// FileType is one kind of document: a description and its extensions without
// the dot.
type FileType struct {
	Name       string
	Extensions []string
}

var (
	idPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	versionPattern   = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}$`)
	schemePattern    = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,31}$`)
	extensionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]{0,15}$`)
	exePattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.exe$`)
)

// text checks one string that will be written between quotes and returns it
// escaped: $ is NSIS's escape character and a quote ends the string. A newline
// or other control character cannot be written inside a string, so it is an
// error rather than something to guess a meaning for.
func text(field, value string) (string, error) {
	if strings.IndexFunc(value, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0 {
		return "", fmt.Errorf("winpkg: %s %q cannot contain a newline or other control character", field, value)
	}
	value = strings.ReplaceAll(value, "$", "$$")
	value = strings.ReplaceAll(value, `"`, `$\"`)
	return value, nil
}

// numericVersion pads a version to the four numbers a Windows version resource
// holds.
func numericVersion(version string) (string, error) {
	parts := strings.Split(version, ".")
	for _, part := range parts {
		if number, err := strconv.Atoi(part); err != nil || number > 65535 {
			return "", fmt.Errorf("winpkg: version %q: each part must be a number up to 65535", version)
		}
	}
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	return strings.Join(parts, "."), nil
}

// Generate renders the NSIS script. The same Script gives the same bytes.
func (script Script) Generate() ([]byte, error) {
	name := script.Name
	switch {
	case name == "":
		return nil, errors.New("winpkg: the application needs a name")
	case strings.ContainsAny(name, `<>:"/\|?*`), strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return nil, fmt.Errorf("winpkg: the name %q is used as a directory name, so it cannot contain < > : \" / \\ | ? * or end in a dot or space", name)
	case !idPattern.MatchString(script.ID):
		return nil, fmt.Errorf("winpkg: the identifier %q must be letters, digits, . _ - (it names a registry key)", script.ID)
	case !versionPattern.MatchString(script.Version) && !packageversion.IsPrerelease(script.Version):
		return nil, fmt.Errorf("winpkg: the version %q must be a numeric version or a portable prerelease", script.Version)
	case !exePattern.MatchString(script.Executable):
		return nil, fmt.Errorf("winpkg: the executable %q must be a plain file name ending in .exe", script.Executable)
	case script.Program == "" || script.Output == "":
		return nil, errors.New("winpkg: the program and the installer paths are required")
	}
	for _, scheme := range script.URLSchemes {
		if !schemePattern.MatchString(scheme) {
			return nil, fmt.Errorf("winpkg: %q is not a link scheme", scheme)
		}
	}
	for _, kind := range script.FileTypes {
		if len(kind.Extensions) == 0 {
			return nil, fmt.Errorf("winpkg: the file type %q has no extension", kind.Name)
		}
		for _, extension := range kind.Extensions {
			if !extensionPattern.MatchString(extension) {
				return nil, fmt.Errorf("winpkg: %q is not a file extension", extension)
			}
		}
	}
	files, err := checkedExtraFiles(script.Files)
	if err != nil {
		return nil, err
	}
	scope := script.Scope
	if scope == "" {
		scope = ScopeUser
	}
	if scope != ScopeUser && scope != ScopeMachine {
		return nil, fmt.Errorf("winpkg: unknown scope %q", script.Scope)
	}
	if script.Arch != "amd64" && script.Arch != "arm64" {
		return nil, fmt.Errorf("winpkg: unknown architecture %q; use amd64 or arm64", script.Arch)
	}
	base, _, _ := strings.Cut(script.Version, "-")
	numeric, err := numericVersion(base)
	if err != nil {
		return nil, err
	}
	publisher := script.Publisher
	if publisher == "" {
		publisher = name
	}

	fields := map[string]string{}
	for field, value := range map[string]string{
		"name": name, "version": script.Version, "publisher": publisher, "url": script.URL, "id": script.ID,
		"executable": script.Executable, "program": script.Program, "icon": script.Icon, "output": script.Output,
	} {
		escaped, err := text(field, value)
		if err != nil {
			return nil, err
		}
		fields[field] = escaped
	}

	root, installDir, level := "HKCU", `$LOCALAPPDATA\Programs\${APP_NAME}`, "user"
	if scope == ScopeMachine {
		root, installDir, level = "HKLM", `$PROGRAMFILES64\${APP_NAME}`, "admin"
	}
	iconFile := strings.TrimSuffix(script.Executable, ".exe") + ".ico"

	var b strings.Builder
	line := func(format string, arguments ...any) { fmt.Fprintf(&b, format+"\n", arguments...) }

	line("; Generated by viva package. Edit viva.toml, not this file.")
	line("Unicode true")
	line("SetCompressor /SOLID lzma")
	line("ManifestDPIAware true")
	// The WinVer checks read GetVersionEx, which Windows 8.1 and later fake to
	// 6.2 unless the manifest names the running version. Naming every version
	// the installer can run on keeps ${AtLeastWin8.1} and ${AtLeastWin10} true
	// where they hold.
	line("ManifestSupportedOS Win7 Win8 Win8.1 Win10")
	line("")
	line(`!define APP_NAME "%s"`, fields["name"])
	line(`!define APP_VERSION "%s"`, fields["version"])
	line(`!define APP_PUBLISHER "%s"`, fields["publisher"])
	if script.URL != "" {
		line(`!define APP_URL "%s"`, fields["url"])
	}
	line(`!define APP_ID "%s"`, fields["id"])
	line(`!define APP_EXE "%s"`, fields["executable"])
	line(`!define APP_ICON "%s"`, iconFile)
	line(`!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP_ID}"`)
	line(`!define APP_CAPABILITIES "Software\${APP_ID}\Capabilities"`)
	line("")
	line(`!include "MUI2.nsh"`)
	line(`!include "LogicLib.nsh"`)
	line(`!include "WinVer.nsh"`)
	line(`!include "x64.nsh"`)
	line(`!include "Sections.nsh"`)
	line("")
	line(`Name "${APP_NAME}"`)
	line(`OutFile "%s"`, fields["output"])
	line(`BrandingText "${APP_NAME} ${APP_VERSION}"`)
	line(`RequestExecutionLevel %s`, level)
	line(`InstallDir "%s"`, installDir)
	line("")
	line(`!define MUI_ABORTWARNING`)
	if script.Icon != "" {
		line(`!define MUI_ICON "%s"`, fields["icon"])
		line(`!define MUI_UNICON "%s"`, fields["icon"])
	}
	if scope == ScopeUser {
		line(`!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"`)
	}
	line(`!define MUI_FINISHPAGE_SHOWREADME`)
	line(`!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(CREATE_DESKTOP_SHORTCUT)"`)
	line(`!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut`)
	line(`!insertmacro MUI_PAGE_WELCOME`)
	line(`!insertmacro MUI_PAGE_DIRECTORY`)
	line(`!insertmacro MUI_PAGE_INSTFILES`)
	if scope == ScopeUser {
		line(`!define MUI_PAGE_CUSTOMFUNCTION_PRE FinishPagePre`)
	}
	line(`!insertmacro MUI_PAGE_FINISH`)
	line(`!insertmacro MUI_UNPAGE_CONFIRM`)
	line(`!insertmacro MUI_UNPAGE_INSTFILES`)
	line(`!insertmacro MUI_LANGUAGE "English"`)
	line(`!insertmacro MUI_LANGUAGE "SimpChinese"`)
	line("")
	line(`Var ClosedDir`)
	if scope == ScopeUser {
		line(`Var WasUpgrade`)
	}
	line("")
	line(`LangString CLOSE_APP ${LANG_ENGLISH} "${APP_NAME} is running. It will be closed to continue.$\r$\n$\r$\nSave anything unsaved in ${APP_NAME}, then click OK to continue or Cancel to stop."`)
	line(`LangString CLOSE_APP ${LANG_SIMPCHINESE} "检测到 ${APP_NAME} 正在运行，继续前会先关闭它。$\r$\n$\r$\n请先保存 ${APP_NAME} 中尚未保存的内容，然后点击“确定”继续，或点击“取消”中止。"`)
	line(`LangString CLOSE_APP_QUIT ${LANG_ENGLISH} "${APP_NAME} is still running.$\r$\n$\r$\nPlease quit ${APP_NAME} completely (including from the system tray), then click Retry to continue or Cancel to abort."`)
	line(`LangString CLOSE_APP_QUIT ${LANG_SIMPCHINESE} "检测到 ${APP_NAME} 正在运行。$\r$\n$\r$\n请先彻底退出 ${APP_NAME}（可在系统托盘右键选择退出），然后点击“重试”继续，或点击“取消”中止。"`)
	line(`LangString CHECK_APP_FAILED ${LANG_ENGLISH} "Setup cannot determine whether the installed app is running:$\r$\n$INSTDIR\${APP_EXE}$\r$\n$\r$\nClose the app, then retry. If the problem persists, run setup with sufficient permissions, or cancel."`)
	line(`LangString CHECK_APP_FAILED ${LANG_SIMPCHINESE} "安装程序无法确定已安装的应用是否正在运行：$\r$\n$INSTDIR\${APP_EXE}$\r$\n$\r$\n请关闭应用后重试。如果问题仍然存在，请以足够的权限运行安装程序，或取消操作。"`)
	line(`LangString CLEANUP_APP_FAILED ${LANG_ENGLISH} "Setup could not remove or schedule removal of an old executable in:$\r$\n$INSTDIR$\r$\n$\r$\nClose the app and any programs using it, then retry. You can also cancel and uninstall again with sufficient permissions."`)
	line(`LangString CLEANUP_APP_FAILED ${LANG_SIMPCHINESE} "安装程序无法删除或安排删除以下目录中的旧可执行文件：$\r$\n$INSTDIR$\r$\n$\r$\n请关闭应用及使用它的程序后重试。也可以取消，然后以足够的权限重新卸载。"`)
	line(`LangString CREATE_DESKTOP_SHORTCUT ${LANG_ENGLISH} "Create a desktop shortcut"`)
	line(`LangString CREATE_DESKTOP_SHORTCUT ${LANG_SIMPCHINESE} "创建桌面快捷方式"`)
	if script.Arch == "amd64" {
		line(`LangString NEEDS_ARCH ${LANG_ENGLISH} "${APP_NAME} needs 64-bit Windows."`)
		line(`LangString NEEDS_ARCH ${LANG_SIMPCHINESE} "${APP_NAME} 需要 64 位 Windows。"`)
	} else {
		line(`LangString NEEDS_ARCH ${LANG_ENGLISH} "This ${APP_NAME} is built for Windows on ARM64."`)
		line(`LangString NEEDS_ARCH ${LANG_SIMPCHINESE} "此 ${APP_NAME} 适用于 ARM64 版 Windows。"`)
	}
	// On an older Windows than the program needs, the loader refuses it or it
	// stops before it could log or show a message. Stop at the installer instead.
	windowsCheck, windowsEnglish, windowsChinese := windowsRequirement(script.Windows)
	line(`LangString NEEDS_WINDOWS ${LANG_ENGLISH} "${APP_NAME} needs %s or later."`, windowsEnglish)
	line(`LangString NEEDS_WINDOWS ${LANG_SIMPCHINESE} "${APP_NAME} 需要 %s 或更高版本。"`, windowsChinese)
	line("")
	line(`VIProductVersion "%s"`, numeric)
	line(`VIFileVersion "%s"`, numeric)
	for _, language := range []string{"ENGLISH", "SIMPCHINESE"} {
		for _, pair := range [][2]string{
			{"ProductName", "${APP_NAME}"}, {"CompanyName", "${APP_PUBLISHER}"},
			{"FileDescription", "${APP_NAME} Setup"}, {"FileVersion", "${APP_VERSION}"}, {"ProductVersion", "${APP_VERSION}"},
		} {
			line(`VIAddVersionKey /LANG=${LANG_%s} "%s" "%s"`, language, pair[0], pair[1])
		}
	}
	line("")

	// Detect whether $INSTDIR\${APP_EXE} is currently running via Win32
	// Toolhelp32 snapshots and QueryFullProcessImageNameW (no external plugin
	// or subprocess needed). Matching the full image path leaves a same-named
	// copy running from another directory (such as a portable or development
	// build) untouched. An interactive install or uninstall then asks and closes
	// the running copy via the Restart Manager, which shuts down processes
	// loaded from that image whether or not they have a window. Silent installs
	// (/S, used by the auto-updater) close nothing so they never abort
	// unattended updates.
	line(`!macro CheckRunning un`)
	line(`Function ${un}IsAppRunning`)
	line(`  ${IfNot} ${FileExists} "$INSTDIR\${APP_EXE}"`)
	line(`    StrCpy $0 0`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  Push $1`)
	line(`  Push $2`)
	line(`  Push $3`)
	line(`  Push $4`)
	line(`  Push $5`)
	line(`  Push $6`)
	line(`  Push $7`)
	line(`  Push $8`)
	line(`  Push $9`)
	line(`  ; 0 = absent, 1 = running, 2 = unable to determine.`)
	line(`  StrCpy $0 2`)
	line(`  System::Call 'kernel32::CreateToolhelp32Snapshot(i 2, i 0) p.r1'`)
	line(`  ${If} $1 P<> -1`)
	line(`    ; 32-bit PROCESSENTRY32W: 9*4-byte header + WCHAR[260] = 556 bytes.`)
	line(`    System::Call '*(i 556, i 0, i 0, p 0, i 0, i 0, i 0, i 0, i 0, &w260 "") p.r2'`)
	line(`    ${If} $2 P<> 0`)
	line(`      System::Call 'kernel32::Process32FirstW(p r1, p r2) i.r3'`)
	line(`      ${If} $3 != 0`)
	line(`        StrCpy $0 0`)
	line(`      ${EndIf}`)
	line(`      ${DoWhile} $3 != 0`)
	line(`        System::Call '*$2(i, i, i .r5, p, i, i, i, i, i, &w260 .r4)'`)
	line(`        ${If} $4 == "${APP_EXE}"`)
	line(`          ; PROCESS_QUERY_LIMITED_INFORMATION = 0x1000`)
	line(`          System::Call 'kernel32::OpenProcess(i 0x1000, i 0, i r5) p.r6'`)
	line(`          ${If} $6 P<> 0`)
	line(`            StrCpy $8 ${NSIS_MAX_STRLEN}`)
	line(`            System::Call 'kernel32::QueryFullProcessImageNameW(p r6, i 0, t .r7, *i r8r8) i.r9'`)
	line(`            System::Call 'kernel32::CloseHandle(p r6)'`)
	line(`            ${If} $9 != 0`)
	line(`            ${AndIf} $7 == "$INSTDIR\${APP_EXE}"`)
	line(`              StrCpy $0 1`)
	line(`              ${ExitDo}`)
	line(`            ${ElseIf} $9 == 0`)
	line(`              StrCpy $0 2`)
	line(`            ${EndIf}`)
	line(`          ${Else}`)
	line(`            StrCpy $0 2`)
	line(`          ${EndIf}`)
	line(`        ${EndIf}`)
	line(`        System::Call 'kernel32::Process32NextW(p r1, p r2) i.r3'`)
	line(`      ${Loop}`)
	line(`      System::Free $2`)
	line(`    ${EndIf}`)
	line(`    System::Call 'kernel32::CloseHandle(p r1)'`)
	line(`  ${EndIf}`)
	line(`  ${If} $0 == 2`)
	line(`    ; Fall back to the Restart Manager when Toolhelp32 cannot inspect a`)
	line(`    ; process. RmGetList reports any process or service holding`)
	line(`    ; $INSTDIR\${APP_EXE} open, so only an empty list proves the app is`)
	line(`    ; absent; a non-empty list authorizes shutdown only after verifying`)
	line(`    ; that a returned PID's full image path matches $INSTDIR\${APP_EXE}.`)
	line(`    Push $R0`)
	line(`    Push $R1`)
	line(`    Push $R2`)
	line(`    Push $R3`)
	line(`    Push $R4`)
	line(`    Push $R5`)
	line(`    Push $R6`)
	line(`    Push $R7`)
	line(`    StrCpy $2 0`)
	line(`    StrCpy $3 0`)
	line(`    StrCpy $4 0`)
	line(`    System::Call '*(&w64 "") p.r2'`)
	line(`    System::Call '*(&w${NSIS_MAX_STRLEN} "$INSTDIR\${APP_EXE}") p.r3'`)
	line(`    ${If} $2 P<> 0`)
	line(`    ${AndIf} $3 P<> 0`)
	line(`      System::Call '*(p r3) p.r4'`)
	line(`      ${If} $4 P<> 0`)
	line(`        System::Call 'rstrtmgr::RmStartSession(*i .r1, i 0, p r2) i.r5'`)
	line(`        ${If} $5 == 0`)
	line(`          System::Call 'rstrtmgr::RmRegisterResources(i r1, i 1, p r4, i 0, p 0, i 0, p 0) i.r5'`)
	line(`          ${If} $5 == 0`)
	line(`            StrCpy $R0 0`)
	line(`            ${Do}`)
	line(`              StrCpy $6 0`)
	line(`              StrCpy $7 0`)
	line(`              StrCpy $8 0`)
	line(`              System::Call 'rstrtmgr::RmGetList(i r1, *i r6r6, *i r7r7, p 0, *i r8r8) i.r5'`)
	line(`              ${If} $5 == 0`)
	line(`              ${AndIf} $6 == 0`)
	line(`                StrCpy $0 0`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              ${If} $5 != 234`)
	line(`              ${AndIf} $5 != 0`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              ${If} $6 == 0`)
	line(`              ${OrIf} $6 u> 4096`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              ; sizeof(RM_PROCESS_INFO) = 668 bytes; dwProcessId is at offset 0.`)
	line(`              IntOp $R1 $6 * 668`)
	line(`              StrCpy $9 0`)
	line(`              System::Call 'kernel32::GlobalAlloc(i 0x0040, i R1) p.r9'`)
	line(`              ${If} $9 P= 0`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              StrCpy $7 $6`)
	line(`              StrCpy $8 0`)
	line(`              System::Call 'rstrtmgr::RmGetList(i r1, *i r6r6, *i r7r7, p r9, *i r8r8) i.r5'`)
	line(`              ${If} $5 == 0`)
	line(`                StrCpy $0 0`)
	line(`                StrCpy $R1 $9`)
	line(`                StrCpy $R2 $7`)
	line(`                ${DoWhile} $R2 > 0`)
	line(`                  System::Call '*$R1(i .R3)'`)
	line(`                  System::Call 'kernel32::OpenProcess(i 0x1000, i 0, i R3) p.R4'`)
	line(`                  ${If} $R4 P<> 0`)
	line(`                    StrCpy $R5 ${NSIS_MAX_STRLEN}`)
	line(`                    System::Call 'kernel32::QueryFullProcessImageNameW(p R4, i 0, t .R6, *i R5R5) i.R7'`)
	line(`                    System::Call 'kernel32::CloseHandle(p R4)'`)
	line(`                    ${If} $R7 != 0`)
	line(`                      ${If} $R6 == "$INSTDIR\${APP_EXE}"`)
	line(`                        StrCpy $0 1`)
	line(`                        ${ExitDo}`)
	line(`                      ${EndIf}`)
	line(`                    ${Else}`)
	line(`                      StrCpy $0 2`)
	line(`                    ${EndIf}`)
	line(`                  ${Else}`)
	line(`                    StrCpy $0 2`)
	line(`                  ${EndIf}`)
	line(`                  IntOp $R1 $R1 + 668`)
	line(`                  IntOp $R2 $R2 - 1`)
	line(`                ${Loop}`)
	line(`                System::Call 'kernel32::GlobalFree(p r9)'`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              System::Call 'kernel32::GlobalFree(p r9)'`)
	line(`              ${If} $5 != 234`)
	line(`                ${ExitDo}`)
	line(`              ${EndIf}`)
	line(`              IntOp $R0 $R0 + 1`)
	line(`            ${LoopWhile} $R0 < 3`)
	line(`          ${EndIf}`)
	line(`          System::Call 'rstrtmgr::RmEndSession(i r1)'`)
	line(`        ${EndIf}`)
	line(`        System::Free $4`)
	line(`      ${EndIf}`)
	line(`    ${EndIf}`)
	line(`    ${If} $3 P<> 0`)
	line(`      System::Free $3`)
	line(`    ${EndIf}`)
	line(`    ${If} $2 P<> 0`)
	line(`      System::Free $2`)
	line(`    ${EndIf}`)
	line(`    Pop $R7`)
	line(`    Pop $R6`)
	line(`    Pop $R5`)
	line(`    Pop $R4`)
	line(`    Pop $R3`)
	line(`    Pop $R2`)
	line(`    Pop $R1`)
	line(`    Pop $R0`)
	line(`  ${EndIf}`)
	line(`  Pop $9`)
	line(`  Pop $8`)
	line(`  Pop $7`)
	line(`  Pop $6`)
	line(`  Pop $5`)
	line(`  Pop $4`)
	line(`  Pop $3`)
	line(`  Pop $2`)
	line(`  Pop $1`)
	line(`FunctionEnd`)
	line("")
	line(`; Closes the programs holding $INSTDIR\${APP_EXE}: the Restart Manager`)
	line(`; reports the ones using that image and shuts them down, window or not.`)
	line(`Function ${un}CloseRunningApp`)
	line(`  Push $0`)
	line(`  Push $1`)
	line(`  Push $2`)
	line(`  Push $3`)
	line(`  Push $4`)
	line(`  System::Call '*(&w64 "") p.r1'`)
	line(`  System::Call '*(&w260 "$INSTDIR\${APP_EXE}") p.r2'`)
	line(`  System::Call '*(p r2) p.r3'`)
	line(`  System::Call 'rstrtmgr::RmStartSession(*i .r0, i 0, p r1) i.r4'`)
	line(`  ${If} $4 == 0`)
	line(`    System::Call 'rstrtmgr::RmRegisterResources(i r0, i 1, p r3, i 0, p 0, i 0, p 0) i.r4'`)
	line(`    ${If} $4 == 0`)
	line(`      ; RmForceShutdown: a copy started at login has no window to answer an`)
	line(`      ; end-session message, and setup has already asked the user.`)
	line(`      System::Call 'rstrtmgr::RmShutdown(i r0, i 1, p 0) i.r4'`)
	line(`    ${EndIf}`)
	line(`    System::Call 'rstrtmgr::RmEndSession(i r0)'`)
	line(`  ${EndIf}`)
	line(`  System::Free $3`)
	line(`  System::Free $2`)
	line(`  System::Free $1`)
	line(`  Pop $4`)
	line(`  Pop $3`)
	line(`  Pop $2`)
	line(`  Pop $1`)
	line(`  Pop $0`)
	line(`FunctionEnd`)
	line("")
	line(`; Gives the closed program up to three seconds to leave the process table.`)
	line(`Function ${un}WaitForAppExit`)
	line(`  Push $1`)
	line(`  StrCpy $1 0`)
	line(`  wait_for_exit:`)
	line(`  Call ${un}IsAppRunning`)
	line(`  ${If} $0 != 1`)
	line(`    Pop $1`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  IntOp $1 $1 + 1`)
	line(`  ${If} $1 > 15`)
	line(`    Pop $1`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  Sleep 200`)
	line(`  Goto wait_for_exit`)
	line(`FunctionEnd`)
	line("")
	line(`Function ${un}WaitForAppClosed`)
	line(`  ${If} ${Silent}`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  Push $0`)
	line(`  check_running:`)
	line(`  Call ${un}IsAppRunning`)
	line(`  ${If} $0 == 2`)
	line(`    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CHECK_APP_FAILED)" /SD IDCANCEL IDRETRY check_running`)
	line(`    Pop $0`)
	line(`    SetErrorLevel 1`)
	line(`    Abort`)
	line(`  ${EndIf}`)
	line(`  ${If} $0 == 1`)
	line(`  ${AndIf} $ClosedDir != "$INSTDIR"`)
	line(`    MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "$(CLOSE_APP)" /SD IDCANCEL IDOK close_running`)
	line(`    Pop $0`)
	line(`    Abort`)
	line(`    close_running:`)
	line(`    StrCpy $ClosedDir "$INSTDIR"`)
	line(`    Call ${un}CloseRunningApp`)
	line(`    Call ${un}WaitForAppExit`)
	line(`    ${If} $0 == 2`)
	line(`      Goto check_running`)
	line(`    ${EndIf}`)
	line(`  ${EndIf}`)
	line(`  Pop $0`)
	line(`FunctionEnd`)
	line(`!macroend`)
	line(`!insertmacro CheckRunning ""`)
	line(`!insertmacro CheckRunning "un."`)
	line("")

	// The installer and the uninstaller each need their own copy of this
	// function, and a macro keeps the two the same.
	//
	// In interactive mode, WaitForAppClosed has already asked and closed the
	// running app. If the image still cannot be deleted—because an external host
	// immediately respawned a background helper (such as a stdio MCP server), an
	// elevated copy could not be stopped, or a scanner holds the file—Windows
	// still permits renaming a running executable aside on the same volume, just
	// as EnsureFileWritable does for native runtime files. Only when both Delete
	// and Rename fail is the user asked to quit and retry.
	line(`!macro EnsureClosed un`)
	line(`Function ${un}EnsureClosed`)
	line(`  ; Start a new check phase after the wizard, but not on an internal retry.`)
	line(`  StrCpy $ClosedDir ""`)
	line(`  retry:`)
	line(`  Call ${un}WaitForAppClosed`)
	line(`  ${IfNot} ${FileExists} "$INSTDIR\${APP_EXE}"`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  ClearErrors`)
	line(`  Delete "$INSTDIR\${APP_EXE}"`)
	line(`  ${IfNot} ${Errors}`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  ; A running image can be renamed even when it cannot be deleted, so move it aside.`)
	line(`  Push $1`)
	line(`  System::Call 'kernel32::GetTickCount()i .r1'`)
	line(`  ClearErrors`)
	line(`  Rename "$INSTDIR\${APP_EXE}" "$INSTDIR\${APP_EXE}.$1.old"`)
	line(`  ${IfNot} ${Errors}`)
	line(`    Pop $1`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  Pop $1`)
	line(`  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CLOSE_APP_QUIT)" /SD IDCANCEL IDRETRY retry`)
	line(`  Abort`)
	line(`FunctionEnd`)
	line(`!macroend`)
	line(`!insertmacro EnsureClosed ""`)
	line(`!insertmacro EnsureClosed "un."`)
	line("")

	// Delete each renamed executable, or confirm that Windows accepted its
	// deletion at reboot. NSIS Delete /REBOOTOK does not report a failure to
	// register the deferred deletion, which is common for unelevated users.
	line(`Function un.CleanupOldExecutables`)
	line(`  Push $0`)
	line(`  Push $1`)
	line(`  Push $2`)
	line(`  cleanup_retry:`)
	line(`  ClearErrors`)
	line(`  FindFirst $1 $2 "$INSTDIR\${APP_EXE}.*.old"`)
	line(`  ${IfNot} ${Errors}`)
	line(`    ${Do}`)
	line(`      ClearErrors`)
	line(`      Delete "$INSTDIR\$2"`)
	line(`      ${If} ${Errors}`)
	line(`        System::Call 'kernel32::MoveFileExW(w "$INSTDIR\$2", p 0, i 4) i.r0'`)
	line(`        ${If} $0 == 0`)
	line(`          FindClose $1`)
	line(`          MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CLEANUP_APP_FAILED)" /SD IDCANCEL IDRETRY cleanup_retry`)
	line(`          Pop $2`)
	line(`          Pop $1`)
	line(`          Pop $0`)
	line(`          SetErrorLevel 1`)
	line(`          Abort`)
	line(`        ${EndIf}`)
	line(`        SetRebootFlag true`)
	line(`      ${EndIf}`)
	line(`      ClearErrors`)
	line(`      FindNext $1 $2`)
	line(`    ${LoopUntil} ${Errors}`)
	line(`    FindClose $1`)
	line(`  ${EndIf}`)
	line(`  Pop $2`)
	line(`  Pop $1`)
	line(`  Pop $0`)
	line(`FunctionEnd`)
	line("")

	// A native file the program loads at runtime is held open like the program
	// image itself. Windows allows renaming it aside but not deleting or
	// overwriting it, so every extra file gets the same treatment before File
	// writes over it. The caller pushes the installed path.
	line(`Function EnsureFileWritable`)
	line(`  Exch $0`)
	line(`  Push $1`)
	line(`  retry_file:`)
	line(`  ClearErrors`)
	line(`  Delete "$0"`)
	line(`  ${IfNot} ${Errors}`)
	line(`    Pop $1`)
	line(`    Pop $0`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  ; A loaded image can be renamed but not deleted, so move it aside.`)
	line(`  System::Call 'kernel32::GetTickCount()i .r1'`)
	line(`  ClearErrors`)
	line(`  Rename "$0" "$0.$1.old"`)
	line(`  ${IfNot} ${Errors}`)
	line(`    Pop $1`)
	line(`    Pop $0`)
	line(`    Return`)
	line(`  ${EndIf}`)
	line(`  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CLOSE_APP_QUIT)" /SD IDCANCEL IDRETRY retry_file`)
	line(`  Abort`)
	line(`FunctionEnd`)
	line("")

	// The finish page runs after installation. The checkbox is MUI's "show
	// readme" option, so a silent install (/S) skips it and creates no shortcut.
	// The marker records that this installer created the shortcut once; the
	// uninstaller deletes only on that marker, so a same-named shortcut the
	// installer never made survives.
	line(`Function CreateDesktopShortcut`)
	if script.Icon != "" {
		line(`  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_ICON}"`)
	} else {
		line(`  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"`)
	}
	// A failed CreateShortcut leaves the error flag set; do not claim a shortcut
	// the uninstaller would then delete.
	line(`  ${IfNot} ${Errors}`)
	line(`    WriteRegDWORD %s "${UNINSTALL_KEY}" "DesktopShortcut" 1`, root)
	line(`  ${EndIf}`)
	line(`FunctionEnd`)
	line("")

	line(`Function .onInit`)
	line(`  ${IfNot} ${%s}`, windowsCheck)
	line(`    MessageBox MB_OK|MB_ICONSTOP "$(NEEDS_WINDOWS)" /SD IDOK`)
	line(`    Abort`)
	line(`  ${EndIf}`)
	if script.Arch == "amd64" {
		line(`  ${IfNot} ${RunningX64}`)
	} else {
		// A 32-bit installer running on ARM64 reports the native machine through
		// IsWow64Process2: 0xAA64 is 43620.
		line(`  System::Call 'kernel32::GetCurrentProcess()p.r1'`)
		line(`  System::Call 'kernel32::IsWow64Process2(p r1, *i .r2, *i .r3)i .r0'`)
		line(`  ${If} $0 == 0`)
		line(`  ${OrIf} $3 != 43620`)
	}
	line(`    MessageBox MB_OK|MB_ICONSTOP "$(NEEDS_ARCH)" /SD IDOK`)
	line(`    Abort`)
	line(`  ${EndIf}`)
	line(`  SetRegView 64`)
	if scope == ScopeMachine {
		line(`  SetShellVarContext all`)
	} else {
		line(`  SetShellVarContext current`)
	}
	line(`  ; Reinstalling goes where the application already is, unless /D= chose a place.`)
	line(`  ReadRegStr $0 %s "${UNINSTALL_KEY}" "InstallLocation"`, root)
	line(`  ${If} $0 != ""`)
	if scope == ScopeUser {
		line(`    StrCpy $WasUpgrade "1"`)
	}
	line(`    ${If} $INSTDIR == "%s"`, installDir)
	line(`      StrCpy $INSTDIR $0`)
	line(`    ${EndIf}`)
	line(`  ${EndIf}`)
	if scope == ScopeUser {
		line(`  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"`)
		line(`    StrCpy $WasUpgrade "1"`)
		line(`  ${EndIf}`)
		line(`  Call IsAppRunning`)
		line(`  ${If} $0 == 1`)
		line(`    StrCpy $WasUpgrade "1"`)
		line(`  ${EndIf}`)
	}
	line(`  Call WaitForAppClosed`)
	line(`FunctionEnd`)
	line("")
	if scope == ScopeUser {
		line(`; Manual upgrades automatically launch the updated app once installation`)
		line(`; finishes instead of leaving the user on an extra Finish confirmation page.`)
		line(`Function FinishPagePre`)
		line(`  ${If} $WasUpgrade == "1"`)
		line(`    SetOutPath "$INSTDIR"`)
		line(`    Exec '"$INSTDIR\${APP_EXE}"'`)
		line(`    Quit`)
		line(`  ${EndIf}`)
		line(`FunctionEnd`)
		line("")
	}
	line(`Function un.onInit`)
	line(`  SetRegView 64`)
	if scope == ScopeMachine {
		line(`  SetShellVarContext all`)
	} else {
		line(`  SetShellVarContext current`)
	}
	line(`  Call un.WaitForAppClosed`)
	line(`FunctionEnd`)
	line("")

	line(`Section "${APP_NAME}" SecMain`)
	line(`  SectionIn RO`)
	if scope == ScopeUser {
		line(`  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"`)
		line(`    StrCpy $WasUpgrade "1"`)
		line(`  ${EndIf}`)
	}
	line(`  Call EnsureClosed`)
	line(`  ; What an earlier update moved aside goes once nothing holds it.`)
	line(`  ClearErrors`)
	line(`  Delete "$INSTDIR\${APP_EXE}.*.old"`)
	for _, file := range files {
		line(`  Delete "$INSTDIR\%s.*.old"`, strings.ReplaceAll(file.Destination, "/", `\`))
	}
	line(`  SetOutPath "$INSTDIR"`)
	line(`  ; The program's modification time would otherwise be stored in the installer`)
	line(`  ; and make every build of the same program differ.`)
	line(`  SetDateSave off`)
	line(`  File "/oname=${APP_EXE}" "%s"`, fields["program"])
	if script.Icon != "" {
		line(`  File "/oname=${APP_ICON}" "%s"`, fields["icon"])
		line(`  CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_ICON}"`)
	} else {
		line(`  CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"`)
	}
	if len(files) > 0 {
		line(`  ; Native files the program loads at runtime.`)
	}
	for _, file := range files {
		source, err := text("file", file.Source)
		if err != nil {
			return nil, err
		}
		directory := `$INSTDIR`
		if parent := path.Dir(file.Destination); parent != "." {
			directory += `\` + strings.ReplaceAll(parent, "/", `\`)
		}
		destination := `$INSTDIR\` + strings.ReplaceAll(file.Destination, "/", `\`)
		line(`  SetOutPath "%s"`, directory)
		line(`  Push "%s"`, destination)
		line(`  Call EnsureFileWritable`)
		line(`  File "/oname=%s" "%s"`, path.Base(file.Destination), source)
	}
	if len(files) > 0 {
		line(`  SetOutPath "$INSTDIR"`)
	}
	line(`  WriteUninstaller "$INSTDIR\Uninstall.exe"`)
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"`, root)
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "DisplayVersion" "${APP_VERSION}"`, root)
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "Publisher" "${APP_PUBLISHER}"`, root)
	if script.URL != "" {
		line(`  WriteRegStr %s "${UNINSTALL_KEY}" "URLInfoAbout" "${APP_URL}"`, root)
	}
	if script.Icon != "" {
		line(`  WriteRegStr %s "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_ICON}"`, root)
	} else {
		line(`  WriteRegStr %s "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"`, root)
	}
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'`, root)
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'`, root)
	line(`  WriteRegStr %s "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"`, root)
	line(`  WriteRegDWORD %s "${UNINSTALL_KEY}" "NoModify" 1`, root)
	line(`  WriteRegDWORD %s "${UNINSTALL_KEY}" "NoRepair" 1`, root)
	for _, scheme := range script.URLSchemes {
		key := `Software\Classes\` + scheme
		line(`  WriteRegStr %s "%s" "" "URL:${APP_NAME}"`, root, key)
		line(`  WriteRegStr %s "%s" "URL Protocol" ""`, root, key)
		line(`  WriteRegStr %s "%s\DefaultIcon" "" '"$INSTDIR\${APP_EXE}",0'`, root, key)
		line(`  WriteRegStr %s "%s\shell\open\command" "" '"$INSTDIR\${APP_EXE}" "%%1"'`, root, key)
	}
	if len(script.FileTypes) > 0 {
		appKey := `Software\Classes\Applications\${APP_EXE}`
		line(`  WriteRegStr %s "%s" "FriendlyAppName" "${APP_NAME}"`, root, appKey)
		line(`  WriteRegStr %s "%s" "ApplicationCompany" "${APP_PUBLISHER}"`, root, appKey)
		line(`  WriteRegStr %s "%s\DefaultIcon" "" '"$INSTDIR\${APP_EXE}",0'`, root, appKey)
		line(`  WriteRegStr %s "%s\shell\open\command" "" '"$INSTDIR\${APP_EXE}" "%%1"'`, root, appKey)
		line(`  WriteRegStr %s "${APP_CAPABILITIES}" "ApplicationName" "${APP_NAME}"`, root)
		line(`  WriteRegStr %s "${APP_CAPABILITIES}" "ApplicationDescription" "${APP_NAME}"`, root)
		line(`  WriteRegStr %s "${APP_CAPABILITIES}" "ApplicationIcon" '"$INSTDIR\${APP_EXE}",0'`, root)
		line(`  WriteRegStr %s "Software\RegisteredApplications" "${APP_ID}" "${APP_CAPABILITIES}"`, root)
	}
	for _, kind := range script.FileTypes {
		name, err := text("file type", kind.Name)
		if err != nil {
			return nil, err
		}
		progID := script.ID + "." + kind.Extensions[0]
		key := `Software\Classes\` + progID
		line(`  WriteRegStr %s "%s" "" "%s"`, root, key, name)
		line(`  WriteRegStr %s "%s" "FriendlyTypeName" "%s"`, root, key, name)
		line(`  WriteRegStr %s "%s\DefaultIcon" "" '"$INSTDIR\${APP_EXE}",0'`, root, key)
		line(`  WriteRegStr %s "%s\shell\open\command" "" '"$INSTDIR\${APP_EXE}" "%%1"'`, root, key)
		for _, extension := range kind.Extensions {
			line(`  WriteRegStr %s "Software\Classes\Applications\${APP_EXE}\SupportedTypes" ".%s" ""`, root, extension)
			line(`  WriteRegStr %s "Software\Classes\.%s\OpenWithProgids" "%s" ""`, root, extension, progID)
			line(`  WriteRegStr %s "${APP_CAPABILITIES}\FileAssociations" ".%s" "%s"`, root, extension, progID)
		}
	}
	if len(script.FileTypes) > 0 || len(script.URLSchemes) > 0 {
		line(`  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'`)
	}
	line(`  SectionGetSize ${SecMain} $0`)
	line(`  WriteRegDWORD %s "${UNINSTALL_KEY}" "EstimatedSize" $0`, root)
	line(`SectionEnd`)
	line("")

	// Only what the installer wrote is removed; the directory goes if that
	// leaves it empty.
	line(`Section "Uninstall"`)
	line(`  Call un.EnsureClosed`)
	line(`  Call un.CleanupOldExecutables`)
	line(`  Delete "$INSTDIR\${APP_EXE}"`)
	if script.Icon != "" {
		line(`  Delete "$INSTDIR\${APP_ICON}"`)
	}
	for _, file := range files {
		line(`  Delete "$INSTDIR\%s.*.old"`, strings.ReplaceAll(file.Destination, "/", `\`))
		line(`  Delete /REBOOTOK "$INSTDIR\%s"`, strings.ReplaceAll(file.Destination, "/", `\`))
	}
	for _, directory := range extraDirs(files) {
		line(`  RMDir "$INSTDIR\%s"`, strings.ReplaceAll(directory, "/", `\`))
	}
	line(`  Delete "$SMPROGRAMS\${APP_NAME}.lnk"`)
	line(`  ReadRegDWORD $0 %s "${UNINSTALL_KEY}" "DesktopShortcut"`, root)
	line(`  ${If} $0 == 1`)
	line(`    Delete "$DESKTOP\${APP_NAME}.lnk"`)
	line(`  ${EndIf}`)
	line(`  Delete "$INSTDIR\Uninstall.exe"`)
	line(`  RMDir "$INSTDIR"`)
	for _, scheme := range script.URLSchemes {
		line(`  DeleteRegKey %s "Software\Classes\%s"`, root, scheme)
	}
	for _, kind := range script.FileTypes {
		progID := script.ID + "." + kind.Extensions[0]
		for _, extension := range kind.Extensions {
			line(`  DeleteRegValue %s "Software\Classes\.%s\OpenWithProgids" "%s"`, root, extension, progID)
		}
		line(`  DeleteRegKey %s "Software\Classes\%s"`, root, progID)
	}
	if len(script.FileTypes) > 0 {
		line(`  DeleteRegKey %s "Software\Classes\Applications\${APP_EXE}"`, root)
		line(`  DeleteRegValue %s "Software\RegisteredApplications" "${APP_ID}"`, root)
		line(`  DeleteRegKey %s "${APP_CAPABILITIES}"`, root)
	}
	if len(script.FileTypes) > 0 || len(script.URLSchemes) > 0 {
		line(`  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'`)
	}
	line(`  DeleteRegKey %s "${UNINSTALL_KEY}"`, root)
	line(`SectionEnd`)
	return []byte(b.String()), nil
}
