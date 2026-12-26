package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client is a thin HTTP client for the Karakuri API.
//
// Authentication is handled here rather than by each command: access tokens
// last minutes, so every call resolves a fresh one from the cached session,
// refreshing when it is close to expiry.
type Client struct {
	BaseURL string
	HTTP    *http.Client

	// session caches the credential for the process lifetime. Refresh tokens
	// rotate on every use, so holding one in memory avoids re-reading (and
	// re-spending) the file on each call within a single command.
	session *Session
}

func New(baseURL string) *Client {
	if baseURL == "" {
		baseURL = "http://localhost:8080/api/v1"
	}
	return &Client{
		BaseURL: baseURL,
		HTTP:    &http.Client{Timeout: 120 * time.Second},
	}
}

// WithTimeout returns a copy of c whose requests are bounded by d instead of
// the default, for the few calls that legitimately run for minutes. c itself
// is left as it was.
func (c *Client) WithTimeout(d time.Duration) *Client {
	long := *c
	long.HTTP = &http.Client{Timeout: d}
	return &long
}

// do issues an unauthenticated request. Used for the login and refresh
// endpoints, where the credential is the body.
func (c *Client) do(method, path string, body any) ([]byte, int, error) {
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, c.unreachable(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return data, resp.StatusCode, err
}

// unreachable explains a request that never got an answer. The transport's
// own "dial tcp ...: connection refused" does not say that it is the Karakuri
// server that is missing, nor which flag points the CLI somewhere else. A
// request the caller cancelled is left as it is: nothing was unreachable.
func (c *Client) unreachable(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("cannot reach the Karakuri API at %s: %w\nIs the server running? Point the CLI at another one with --api-url", c.BaseURL, err)
}

// doAuth issues an authenticated request, attaching a valid access token.
func (c *Client) doAuth(method, path string, body any) ([]byte, int, error) {
	return c.doAuthContext(context.Background(), method, path, body)
}

// doAuthContext is doAuth for a request the caller may abandon: cancelling ctx
// drops the connection, which is how the server learns nobody is waiting.
func (c *Client) doAuthContext(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	token, err := c.accessToken()
	if err != nil {
		return nil, 0, err
	}
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, c.unreachable(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	// A 401 means the server no longer accepts the cached token, e.g. it was
	// revoked. Printed as output it came out as the error body and exit 0.
	if resp.StatusCode == http.StatusUnauthorized {
		return data, resp.StatusCode, fmt.Errorf("%s\nThe server no longer accepts your session; run `krk auth login` to sign in again", apiMessage(data, resp.StatusCode))
	}
	// A 403 is a policy decision, not a transport failure — surface the
	// server's reason rather than an empty body and a status code.
	if resp.StatusCode == http.StatusForbidden {
		return data, resp.StatusCode, fmt.Errorf("%s\nYou are logged in, but your role does not allow this; `krk auth whoami` shows who you are, and an administrator can grant a role with `krk auth bindings add`", apiMessage(data, resp.StatusCode))
	}
	// A 404 is almost always a mistyped or stale ID. Its plain-text body is
	// not JSON, so printed as output it came out as "null" and exit 0.
	if resp.StatusCode == http.StatusNotFound {
		return data, resp.StatusCode, fmt.Errorf("%s\n%s", notFoundMessage(data), notFoundHint(path))
	}
	return data, resp.StatusCode, nil
}

// listCommands maps the first segment of an API path to the command that
// lists its IDs, so a 404 on `krk artifact get` points at `krk artifact list`
// rather than at objectives.
var listCommands = map[string]string{
	"artifacts":   "krk artifact list",
	"checkpoints": "krk checkpoint list",
	"domains":     "krk domain list",
	"objectives":  "krk objective list",
	"reports":     "krk report list",
	"twins":       "krk twin list",
	"verifiers":   "krk verifier list",
}

// notFoundHint says which list command shows the IDs that exist for path;
// a path with no list command keeps the generic hint.
func notFoundHint(path string) string {
	segment, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	segment, _, _ = strings.Cut(segment, "?")
	if list, ok := listCommands[segment]; ok {
		return "Check the ID: `" + list + "` shows the ones that exist"
	}
	return "Check the ID: the list command of the same noun shows the ones that exist, e.g. `krk objective list`"
}

// notFoundMessage is the server's reason for a 404, which the handlers write
// either as JSON or as plain text.
func notFoundMessage(data []byte) string {
	if text := strings.TrimSpace(string(data)); text != "" && !strings.HasPrefix(text, "{") {
		return text
	}
	return apiMessage(data, http.StatusNotFound)
}

func (c *Client) Get(path string) ([]byte, int, error) { return c.doAuth(http.MethodGet, path, nil) }
func (c *Client) Post(path string, body any) ([]byte, int, error) {
	return c.doAuth(http.MethodPost, path, body)
}

// PostContext is Post for a call long enough that the user may interrupt it.
func (c *Client) PostContext(ctx context.Context, path string, body any) ([]byte, int, error) {
	return c.doAuthContext(ctx, http.MethodPost, path, body)
}
func (c *Client) Put(path string, body any) ([]byte, int, error) {
	return c.doAuth(http.MethodPut, path, body)
}
func (c *Client) Delete(path string) ([]byte, int, error) {
	return c.doAuth(http.MethodDelete, path, nil)
}

// GetPublic issues an unauthenticated GET, for the endpoints that allow it
// (/health). Used by `krk` before a session exists.
func (c *Client) GetPublic(path string) ([]byte, int, error) {
	return c.do(http.MethodGet, path, nil)
}

func PrintOutput(data []byte, format string) {
	switch format {
	case "quiet":
		return
	case "json":
		// Nothing useful can be done if stdout is gone; the discard is deliberate.
		_, _ = os.Stdout.Write(data)
		_, _ = os.Stdout.Write([]byte("\n"))
	default:
		WritePretty(os.Stdout, data)
	}
}

// WritePretty writes data to w as indented JSON, the pretty format.
func WritePretty(w io.Writer, data []byte) {
	var v any
	_ = json.Unmarshal(data, &v)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
