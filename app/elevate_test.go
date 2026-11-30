package app

import (
	"strings"
	"testing"
)

func TestStartElevatedRejectsArgumentsAProgramCannotReceive(t *testing.T) {
	tooMany := make([]string, maxElevatedArguments+1)
	for _, args := range [][]string{
		{"a\x00b"},
		{"\xff\xfe"},
		{strings.Repeat("x", maxElevatedArgumentLength+1)},
		tooMany,
	} {
		if err := StartElevated(args...); err == nil {
			t.Fatalf("StartElevated accepted %d arguments, first %.20q", len(args), strings.Join(args, " "))
		}
	}
}

func TestElevatedIsFalseWhereNoConsentPromptExists(t *testing.T) {
	if !Supports(CapabilityElevatedLaunch) && Elevated() {
		t.Fatal("a target without elevated launches reports an elevated process")
	}
}
