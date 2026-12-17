//go:build darwin || linux || windows

package capi_test

import (
	"testing"

	"github.com/vivaui/viva/app"
)

func accessNodeByLabel(t *testing.T, nodes []app.AccessNode, label string) app.AccessNode {
	t.Helper()
	for _, node := range nodes {
		if node.Label == label {
			return node
		}
	}
	t.Fatalf("accessibility node %q missing; nodes: %+v", label, nodes)
	return app.AccessNode{}
}
