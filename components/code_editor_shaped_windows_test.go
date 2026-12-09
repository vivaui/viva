package components

import (
	"testing"

	"github.com/vivaui/viva/internal/platform/windows"
)

func TestCodeEditorDirectWriteCarriesBidiOverrideAcrossSoftBreak(t *testing.T) {
	engine := windows.TextEngine()
	if engine == nil {
		t.Fatal("DirectWrite unavailable")
	}
	testCodeEditorBidiOverrideAcrossSoftBreak(t, engine)
}

func TestCodeEditorDirectWriteWrappedRTLRowsShareRightEdge(t *testing.T) {
	engine := windows.TextEngine()
	if engine == nil {
		t.Fatal("DirectWrite unavailable")
	}
	testCodeEditorWrappedRTLRowsShareRightEdge(t, engine)
}

func TestCodeEditorDirectWriteRTLFallbackAlignsGridAndEmptyRows(t *testing.T) {
	engine := windows.TextEngine()
	if engine == nil {
		t.Fatal("DirectWrite unavailable")
	}
	testCodeEditorRTLFallbackAlignsGridAndEmptyRows(t, engine)
}
