// Command capigen writes the generated C ABI files from the explicit
// whitelist in capi/internal/abi and type-checks the Go binding targets.
//
//	go run ./capi/cmd/capigen -root .          # from the repository root
//	go run ./capi/cmd/capigen -root . -check   # fail if generated files are stale
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/capi/internal/abi"
	"github.com/vivaui/viva/capi/internal/capigen"
)

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "report stale generated files instead of writing them")
	flag.Parse()
	if err := run(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, "capigen:", err)
		os.Exit(1)
	}
}

func run(root string, check bool) error {
	files, err := capigen.Generate(abi.Whitelist)
	if err != nil {
		return err
	}
	var stale []string
	for _, rel := range capigen.SortedPaths(files) {
		want := files[rel]
		path := filepath.Join(root, filepath.FromSlash(rel))
		have, readErr := os.ReadFile(path)
		if readErr == nil && bytes.Equal(have, want) {
			continue
		}
		stale = append(stale, rel)
		if check {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			return err
		}
	}
	if check && len(stale) > 0 {
		return fmt.Errorf("generated files are stale; run `go run ./capi/cmd/capigen -root .`:\n  %s", strings.Join(stale, "\n  "))
	}
	return nil
}
