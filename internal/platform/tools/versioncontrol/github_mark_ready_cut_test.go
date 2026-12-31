package versioncontrol

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// The read MarkReady makes first writes nothing, so its cut must not reach a
// caller as a cut write's (Phase 55 step 2). The context is already cancelled,
// so no request leaves the process.
func TestMarkReadyDoesNotPassOnTheCutOfItsRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := &GitHub{client: &http.Client{}, repo: "o/r"}

	err := g.MarkReady(ctx, "", "1")

	if err == nil {
		t.Fatal("MarkReady under a cancelled context succeeded")
	}
	if errors.Is(err, context.Canceled) {
		t.Errorf("the read's error reads as a cut write: %v", err)
	}
}
