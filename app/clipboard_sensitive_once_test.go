package app

import (
	"errors"
	"testing"
)

// A clear that fails must stay retryable so the secret is not stranded on the
// clipboard; once it reaches a terminal result it must not run again.
func TestOnceClearRetriesAfterErrorThenIsIdempotent(t *testing.T) {
	busy := errors.New("clipboard busy")
	results := []struct {
		cleared bool
		err     error
	}{{false, busy}, {false, busy}, {true, nil}}
	calls := 0
	clear := onceClear(func() (bool, error) {
		result := results[calls]
		calls++
		return result.cleared, result.err
	})

	for attempt := 0; attempt < 2; attempt++ {
		if cleared, err := clear(); cleared || !errors.Is(err, busy) {
			t.Fatalf("attempt %d: cleared=%v err=%v, want false, busy", attempt, cleared, err)
		}
	}
	if cleared, err := clear(); !cleared || err != nil {
		t.Fatalf("retry: cleared=%v err=%v, want true, nil", cleared, err)
	}
	if cleared, err := clear(); cleared || err != nil {
		t.Fatalf("after success: cleared=%v err=%v, want false, nil", cleared, err)
	}
	if calls != 3 {
		t.Fatalf("underlying clear ran %d times, want 3", calls)
	}
}

// Finding the clipboard already changed is terminal too.
func TestOnceClearSettlesWhenClipboardChanged(t *testing.T) {
	calls := 0
	clear := onceClear(func() (bool, error) { calls++; return false, nil })
	for range 3 {
		if cleared, err := clear(); cleared || err != nil {
			t.Fatalf("cleared=%v err=%v, want false, nil", cleared, err)
		}
	}
	if calls != 1 {
		t.Fatalf("underlying clear ran %d times, want 1", calls)
	}
}
