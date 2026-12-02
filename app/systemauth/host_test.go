package systemauth

import (
	"context"
	"errors"
	"testing"
)

type stubProvider struct {
	method VerificationMethod
	verify func(ctx context.Context, reason string) error
}

func (p *stubProvider) Method() VerificationMethod { return p.method }
func (p *stubProvider) Verify(ctx context.Context, reason string) error {
	if p.verify == nil {
		return nil
	}
	return p.verify(ctx, reason)
}

func TestUseProviderRoutesMethodAndVerify(t *testing.T) {
	var gotReason string
	release := Use(&stubProvider{
		method: VerificationBiometric,
		verify: func(ctx context.Context, reason string) error {
			gotReason = reason
			return nil
		},
	})
	t.Cleanup(release)

	if got := Method(); got != VerificationBiometric {
		t.Fatalf("Method() = %v, want VerificationBiometric", got)
	}
	if err := Verify(context.Background(), "Unlock vault"); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if gotReason != "Unlock vault" {
		t.Fatalf("reason = %q, want %q", gotReason, "Unlock vault")
	}

	// Reason validation still applies before calling the provider.
	if err := Verify(context.Background(), "   "); err == nil {
		t.Fatal("Verify accepted blank reason")
	}

	// Cancellation never reports success even if the provider returned nil.
	ctx, cancel := context.WithCancel(context.Background())
	releaseCancel := Use(&stubProvider{
		method: VerificationBiometric,
		verify: func(ctx context.Context, reason string) error {
			cancel()
			return nil
		},
	})
	t.Cleanup(releaseCancel)
	if err := Verify(ctx, "Cancel race"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Verify after cancel = %v, want context.Canceled", err)
	}

	// Only one prompt may run at a time.
	started := make(chan struct{})
	proceed := make(chan struct{})
	releaseBusy := Use(&stubProvider{
		method: VerificationBiometric,
		verify: func(ctx context.Context, reason string) error {
			close(started)
			<-proceed
			return nil
		},
	})
	t.Cleanup(releaseBusy)
	done := make(chan error, 1)
	go func() {
		done <- Verify(context.Background(), "First prompt")
	}()
	<-started
	if err := Verify(context.Background(), "Second prompt"); !errors.Is(err, ErrFailed) {
		t.Fatalf("concurrent Verify = %v, want ErrFailed", err)
	}
	close(proceed)
	if err := <-done; err != nil {
		t.Fatalf("first Verify: %v", err)
	}

	// Older release must not clear a newer provider.
	releaseCancel()
	release()
	if got := Method(); got != VerificationBiometric {
		t.Fatalf("older release cleared active provider: Method() = %v", got)
	}
	releaseBusy()
}
