package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func nativeAddRecentDocument(path string) error { return windowsplatform.AddRecentDocument(path) }
