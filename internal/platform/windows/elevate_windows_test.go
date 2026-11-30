//go:build windows

package windows

import (
	"slices"
	"syscall"
	"testing"
	"unsafe"
)

// The command line must read back as the very arguments it was made from, by
// the parser Windows itself offers.
func TestComposeCommandLineRoundTripsThroughTheWindowsParser(t *testing.T) {
	for _, arguments := range [][]string{
		{"--local-terminal=C:\\Program Files\\PowerShell\\7\\pwsh.exe"},
		{"two words", `quote"inside`, `trailing backslash\`, ""},
		{`C:\dir with space\`, `a\\"b`},
	} {
		// The first word of a command line is the program's own name.
		line, err := syscall.UTF16PtrFromString("program.exe " + ComposeCommandLine(arguments))
		if err != nil {
			t.Fatal(err)
		}
		var count int32
		argv, err := syscall.CommandLineToArgv(line, &count)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, count)
		for index := int32(1); index < count; index++ {
			got = append(got, syscall.UTF16ToString(argv[index][:]))
		}
		syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(argv))))
		if !slices.Equal(got, arguments) {
			t.Fatalf("arguments %q came back as %q", arguments, got)
		}
	}
}

func TestElevatedReportsWithoutFailing(t *testing.T) {
	t.Logf("this process is elevated: %v", Elevated())
}
