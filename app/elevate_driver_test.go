//go:build darwin || windows || linux

package app

import (
	"errors"
	"slices"
	"testing"
)

func TestDriverRecordsElevatedStartsWithoutAskingTheSystem(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if err := StartElevated("--shell=C:\\Windows\\System32\\cmd.exe", "two words"); err != nil {
		t.Fatalf("a driver run refused an elevated start: %v", err)
	}
	starts := driver.ElevatedStarts()
	if len(starts) != 1 || !slices.Equal(starts[0], []string{"--shell=C:\\Windows\\System32\\cmd.exe", "two words"}) {
		t.Fatalf("ElevatedStarts = %q", starts)
	}
	starts[0][0] = "changed"
	if driver.ElevatedStarts()[0][0] == "changed" {
		t.Fatal("ElevatedStarts hands out the driver's own slice")
	}
}

func TestDriverAnswersAnElevatedStartWithTheQueuedResult(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	driver.SetElevatedStartResult(ErrElevationDeclined)
	if err := StartElevated("x"); !errors.Is(err, ErrElevationDeclined) {
		t.Fatalf("StartElevated = %v, want the declined prompt", err)
	}
	if len(driver.ElevatedStarts()) != 1 {
		t.Fatal("a declined request is still a request the application made")
	}
}
