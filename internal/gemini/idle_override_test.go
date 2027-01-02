package gemini

import (
	"context"
	"testing"
	"time"
)

func TestSetStreamIdleTimeoutOverride(t *testing.T) {
	defer SetStreamIdleTimeout(0)

	if got := currentStreamIdleTimeout(); got != streamIdleTimeout {
		t.Fatalf("default currentStreamIdleTimeout = %v, want %v", got, streamIdleTimeout)
	}

	SetStreamIdleTimeout(40 * time.Millisecond)
	if got := currentStreamIdleTimeout(); got != 40*time.Millisecond {
		t.Fatalf("override currentStreamIdleTimeout = %v, want 40ms", got)
	}

	ctx, stop := watchStreamIdle(context.Background())
	defer stop()

	// Trigger transition from first-event wait into stream idle timeout.
	progress(ctx)

	select {
	case <-ctx.Done():
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected stream context to cancel after overridden streamIdleTimeout")
	}

	idleErr := streamIdleError(ctx)
	if idleErr == nil {
		t.Fatal("expected non-nil streamIdleError after idle cancellation")
	}
	if !TransientError(idleErr) {
		t.Fatalf("expected streamIdleError to be TransientError, got %v", idleErr)
	}

	SetStreamIdleTimeout(0)
	if got := currentStreamIdleTimeout(); got != streamIdleTimeout {
		t.Fatalf("reset currentStreamIdleTimeout = %v, want %v", got, streamIdleTimeout)
	}
}
