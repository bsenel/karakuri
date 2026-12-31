package software

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
)

// A stop cancels with its own cause, which is what an HTTP client returns; a
// dial that ran out of time sent nothing.
func TestSendWriteReadsAStopsCauseAndAnUndialledConnection(t *testing.T) {
	stop := errors.New("stopped by the owner")
	ctx, cancel := context.WithCancelCause(context.Background())
	unknown, _ := sendWrite(ctx, func() error {
		cancel(stop)
		return fmt.Errorf("post: %w", context.Cause(ctx))
	})
	if !unknown {
		t.Error("a write cut by a stop: unknown = false")
	}
	unknown, _ = sendWrite(context.Background(), func() error {
		return &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
	})
	if unknown {
		t.Error("a connection never dialled: unknown = true")
	}
}
