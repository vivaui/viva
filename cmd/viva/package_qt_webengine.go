package main

import (
	"bytes"
	"debug/buildinfo"
	"debug/elf"
	"fmt"
	"os"
	"strings"
	"unicode"
)

func readQtWebEngineAdapter(path, arch string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading the Qt WebEngine adapter: %w", err)
	}
	file, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("reading the Qt WebEngine adapter ELF: %w", err)
	}
	machines := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64, "loong64": elf.EM_LOONGARCH}
	if file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB || file.Type != elf.ET_DYN || file.Machine != machines[arch] {
		return nil, fmt.Errorf("the Qt WebEngine adapter must be a shared ELF object for linux/%s", arch)
	}
	symbols, err := file.DynamicSymbols()
	if err != nil {
		return nil, fmt.Errorf("reading Qt WebEngine adapter exports: %w", err)
	}
	for _, symbol := range symbols {
		if symbol.Name == "viva_qt_webengine_abi" && symbol.Section != elf.SHN_UNDEF {
			return data, nil
		}
	}
	return nil, fmt.Errorf("%s is missing the Viva Qt WebEngine adapter export", path)
}

func checkQtWebEngineProgram(program, arch string) error {
	info, err := buildinfo.ReadFile(program)
	if err != nil {
		return fmt.Errorf("checking --program for Qt WebEngine support: %w", err)
	}
	var goos, goarch string
	var gtk bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "GOOS":
			goos = setting.Value
		case "GOARCH":
			goarch = setting.Value
		case "-tags":
			tags := strings.FieldsFunc(setting.Value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
			gtk = contains(tags, "vivagtk")
		}
	}
	if goos != "linux" || goarch != arch {
		return fmt.Errorf("--program is for %s/%s, want linux/%s", goos, goarch, arch)
	}
	if !gtk {
		return fmt.Errorf("--program must be built with -tags vivagtk to use the Qt WebEngine adapter")
	}
	return nil
}
