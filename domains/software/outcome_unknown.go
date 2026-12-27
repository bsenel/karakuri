package software

import (
	"context"
	"errors"
	"net"
)

// sendWrite makes one write through an adapter and reports whether its outcome
// is unknown: the request may have been sent, and the call ended by deadline or
// cancellation (Phase 55 step 2). A context that had already ended sends
// nothing, and neither does a connection that was never dialled. It reads the
// error chain, so call it before the error is flattened to text. A stop cancels
// with its own cause, which an HTTP client returns instead of context.Canceled.
func sendWrite(ctx context.Context, write func() error) (unknown bool, err error) {
	ended := ctx.Err() != nil
	if err = write(); err == nil || ended {
		return false, err
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false, err
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		(ctx.Err() != nil && errors.Is(err, context.Cause(ctx))), err
}
