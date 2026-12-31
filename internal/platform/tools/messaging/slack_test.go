package messaging

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"testing/iotest"
)

type cutReply struct{}

func (cutReply) RoundTrip(r *http.Request) (*http.Response, error) {
	body := io.NopCloser(iotest.ErrReader(context.DeadlineExceeded))
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body, Request: r}, nil
}

// Phase 55: a deadline that cuts the reply to a sent message reaches the
// caller as a deadline.
func TestPostMessageKeepsTheDeadlineThatCutItsReply(t *testing.T) {
	s := NewSlack("t", "c")
	s.client = &http.Client{Transport: cutReply{}}

	err := s.PostMessage(context.Background(), "", "hello")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("PostMessage error = %v, want it to match context.DeadlineExceeded", err)
	}
}
