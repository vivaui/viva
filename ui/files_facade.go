package ui

import "github.com/vivaui/viva/gfx"

// FilePath is the absolute path of a file OpenFiles or a FileDropState gave, or
// the empty string where the platform does not give one (a browser).
func FilePath(file gfx.FileDropFile) string {
	if located, ok := file.(interface{ Path() string }); ok {
		return located.Path()
	}
	return ""
}
