package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// langchaingo v0.1.18 drops the model id a response names, on both the
// anthropic and the googleai client, so it is read from the response body here.

type answeredModelKey struct{}

// captureAnsweredModel returns a context under which answeredModelTransport
// writes the answered id into slot. Each call has its own slot, so concurrent
// calls through one client do not share anything.
func captureAnsweredModel(ctx context.Context) (context.Context, *string) {
	slot := new(string)
	return context.WithValue(ctx, answeredModelKey{}, slot), slot
}

// answeredModelTransport reads the top-level field of a 2xx JSON response and
// hands the body on unchanged. A request with no slot passes through unread.
type answeredModelTransport struct {
	base  http.RoundTripper
	field string
}

func newAnsweredModelTransport(base http.RoundTripper, field string) *answeredModelTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &answeredModelTransport{base: base, field: field}
}

func (t *answeredModelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	slot, wanted := req.Context().Value(answeredModelKey{}).(*string)
	if !wanted || err != nil || resp == nil || resp.Body == nil ||
		resp.StatusCode < 200 || resp.StatusCode > 299 || resp.Header.Get("Content-Encoding") != "" {
		return resp, err
	}
	data, rest, whole, readErr := readBounded(resp.Body)
	switch {
	case readErr != nil:
		// Hand the caller a body that reports the error again rather than a
		// silently truncated one.
		resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), errReader{readErr}))
	case !whole:
		resp.Body = rest
	default:
		resp.Body = io.NopCloser(bytes.NewReader(data))
		*slot = stringField(data, t.field)
	}
	return resp, nil
}

// stringField is the string at the top-level key of a JSON object, or empty.
func stringField(data []byte, key string) string {
	var top map[string]json.RawMessage
	var value string
	if json.Unmarshal(data, &top) != nil || json.Unmarshal(top[key], &value) != nil {
		return ""
	}
	return value
}
