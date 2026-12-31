package versioncontrol

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

// cutReply answers the write with status and ends the reply's body with err;
// the read MarkReady makes first is answered in full. A nil err is a body that
// is empty and read to its end.
type cutReply struct {
	status int
	err    error
}

func (c cutReply) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := c.status, io.Reader(strings.NewReader(""))
	switch {
	case r.Method == http.MethodGet:
		status, body = http.StatusOK, strings.NewReader(`{"node_id":"n"}`)
	case c.err != nil:
		body = iotest.ErrReader(c.err)
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(body), Request: r}, nil
}

func replying(status int, err error) *GitHub {
	g := NewGitHub("t", "acme/api")
	g.client = &http.Client{Transport: cutReply{status, err}}
	return g
}

// Phase 55: a deadline that falls after GitHub answered and before the body is
// read must still reach the caller as a deadline.
func TestCreatePRKeepsTheDeadlineThatCutItsReply(t *testing.T) {
	_, err := replying(http.StatusCreated, context.DeadlineExceeded).CreatePR(context.Background(), PullRequest{})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("CreatePR error = %v, want it to match context.DeadlineExceeded", err)
	}
}

// GraphQL reports most failures in the body of a 200, so a reply that was not
// seen is not a success.
func TestMarkReadyWithoutItsReplyIsNotASuccess(t *testing.T) {
	err := replying(http.StatusOK, context.DeadlineExceeded).MarkReady(context.Background(), "", "1")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cut reply: error = %v, want it to match context.DeadlineExceeded", err)
	}
	if err := replying(http.StatusOK, nil).MarkReady(context.Background(), "", "1"); err == nil {
		t.Error("empty reply: MarkReady succeeded")
	}
}

// A review needs nothing from the reply: its 2xx says it was posted.
func TestPostReviewNeedsNoReplyBody(t *testing.T) {
	g := replying(http.StatusOK, context.DeadlineExceeded)

	if err := g.PostReview(context.Background(), "", "1", "", "body", nil); err != nil {
		t.Errorf("PostReview: %v", err)
	}
}

// A refusal is a known outcome, whether or not its explanation arrived.
func TestARefusalWithACutReplyIsNotADeadline(t *testing.T) {
	_, err := replying(http.StatusUnprocessableEntity, context.DeadlineExceeded).CreatePR(context.Background(), PullRequest{})

	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("CreatePR error = %v, want the 422 alone", err)
	}
}
