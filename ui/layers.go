package ui

import "github.com/vivaui/viva/base"

// Band is a compositing band for an application's own overlay; package base
// holds its definition and ui re-exports it.
type Band = base.Band

const (
	LayerContent    = base.LayerContent
	LayerPaneChrome = base.LayerPaneChrome
	LayerDrag       = base.LayerDrag
)
