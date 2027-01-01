package software

import (
	"context"
	"io"
	"net/http"
	"testing"
	"testing/iotest"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

type createdThenCut struct{}

func (createdThenCut) RoundTrip(r *http.Request) (*http.Response, error) {
	body := io.NopCloser(iotest.ErrReader(context.DeadlineExceeded))
	return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: body, Request: r}, nil
}

// Phase 55: the real GitHub adapter, cut while it reads the reply to a sent
// create_pr. The adapter takes no transport, so the default one is swapped.
func TestACreatePRCutWhileItsReplyIsReadHasAnUnknownOutcome(t *testing.T) {
	old := http.DefaultTransport
	http.DefaultTransport = createdThenCut{}
	t.Cleanup(func() { http.DefaultTransport = old })
	env := &gitEnv{id: EnvGit, vc: versioncontrol.NewGitHub("t", "acme/api")}

	res := actOutcome(t, context.Background(), env, "software.act.create_pr",
		map[string]any{"title": "feat: x", "branch": streamBranch})

	requireOutcome(t, res, true)
}
