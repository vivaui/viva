//go:build !js

package desktop_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Any package of crypto links a 32 MiB buffer of the FIPS entropy source.
// Windows charges it to every process, and keeps it resident in the first run of
// a new executable, so nothing an ordinary application links may import one.
func TestApplicationsDoNotLinkTheEntropyBuffer(t *testing.T) {
	for _, system := range []string{"windows", "linux"} {
		list := exec.Command("go", "list", "-deps", "-f", `{{.ImportPath}} {{join .Imports " "}}`, ".")
		list.Env = append(os.Environ(), "GOOS="+system, "GOARCH=amd64", "CGO_ENABLED=0")
		output, err := list.Output()
		if err != nil {
			t.Fatalf("%s: go list: %v", system, err)
		}
		for _, line := range strings.Split(string(output), "\n") {
			importer, imports, _ := strings.Cut(line, " ")
			if strings.HasPrefix(importer, "crypto/") {
				continue
			}
			for _, name := range strings.Fields(imports) {
				if strings.HasPrefix(name, "crypto/") {
					t.Errorf("%s: %s imports %s", system, importer, name)
				}
			}
		}
	}
}
