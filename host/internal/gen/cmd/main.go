package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/vivaui/viva/host/internal/gen"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := gen.Write(abs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
