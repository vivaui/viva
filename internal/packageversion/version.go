// Package packageversion recognizes the portable prerelease subset used by native packages.
package packageversion

import (
	"regexp"
	"strings"
)

// Native package names accept alphanumeric prerelease identifiers separated by dots.
// Numeric identifiers follow SemVer and cannot have leading zeroes.
var prerelease = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-([0-9A-Za-z]+(\.[0-9A-Za-z]+)*)$`)

// IsPrerelease reports whether a version fits the portable prerelease syntax.
func IsPrerelease(version string) bool {
	if !prerelease.MatchString(version) {
		return false
	}
	_, suffix, _ := strings.Cut(version, "-")
	for _, id := range strings.Split(suffix, ".") {
		if len(id) > 1 && id[0] == '0' && strings.Trim(id, "0123456789") == "" {
			return false
		}
	}
	return true
}
