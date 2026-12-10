//go:build darwin && !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

func nativeAddRecentDocument(path string) error { return darwinplatform.AddRecentDocument(path) }
