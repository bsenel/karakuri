package projectmgmt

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

// Phase 55: a deadline that cuts the reply to a sent mutation reaches the
// caller as a deadline.
func TestCreateTicketKeepsTheDeadlineThatCutItsReply(t *testing.T) {
	l := NewLinear("k", "team")
	l.client = &http.Client{Transport: cutReply{}}

	_, err := l.CreateTicket(context.Background(), Ticket{})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("CreateTicket error = %v, want it to match context.DeadlineExceeded", err)
	}
}
