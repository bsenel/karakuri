package llm

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Gemini thinking models attach a thoughtSignature to a functionCall part and
// reject (HTTP 400) the next request when the same part comes back without it.
// langchaingo v0.1.15 sits on generative-ai-go v0.15.1, whose protobuf has no
// field for the signature, so it is lost between response and request.
//
// thoughtSignatureTransport closes that gap at the HTTP layer, below the SDK:
// it records the signature of each functionCall part of a 2xx response, and on a
// later request puts it back on the part that carries the same call.
//
// The client sends history through :streamGenerateContent, whose body is a JSON
// array of responses (no alt=sse; the REST client asks for $alt=json), and a
// single message through :generateContent, whose body is one response object;
// both are read.
const (
	// signatureCapacity bounds the recorded signatures; the oldest goes first.
	signatureCapacity = 512
	// maxSignatureBody bounds what is buffered per message; a larger response
	// or request passes through unread.
	maxSignatureBody = 8 << 20
)

// signatureStore keys a signature by function name plus canonical arguments.
// There is one store per GeminiProvider, shared by every conversation it
// serves: two conversations that call the same tool with the same arguments
// overwrite each other's signature. Whether Gemini rejects a signature that
// came from another conversation is not verified.
type signatureStore struct {
	mu    sync.Mutex
	items map[string]string
	order []string // insertion order, oldest first
}

func (s *signatureStore) put(key, sig string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = make(map[string]string)
	}
	if _, ok := s.items[key]; !ok {
		if len(s.order) >= signatureCapacity {
			delete(s.items, s.order[0])
			s.order = append(s.order[:0], s.order[1:]...)
		}
		s.order = append(s.order, key)
	}
	s.items[key] = sig
}

func (s *signatureStore) get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sig, ok := s.items[key]
	return sig, ok
}

func (s *signatureStore) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

type thoughtSignatureTransport struct {
	base  http.RoundTripper
	store signatureStore
}

func newThoughtSignatureTransport(base http.RoundTripper) *thoughtSignatureTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &thoughtSignatureTransport{base: base}
}

func isGenerateContent(req *http.Request) bool {
	if req.Method != http.MethodPost || req.URL == nil {
		return false
	}
	p := req.URL.Path
	return strings.HasSuffix(p, ":generateContent") || strings.HasSuffix(p, ":streamGenerateContent")
}

func (t *thoughtSignatureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isGenerateContent(req) {
		return t.base.RoundTrip(req)
	}
	req = t.restoreSignatures(req)
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp == nil {
		return resp, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 || resp.Body == nil || resp.Header.Get("Content-Encoding") != "" {
		return resp, nil
	}
	t.recordSignatures(resp)
	return resp, nil
}

// readBounded reads a whole body up to the limit. When the body is larger it
// returns ok=false and a reader that replays what was read followed by the rest.
func readBounded(body io.ReadCloser) (data []byte, rest io.ReadCloser, ok bool, err error) {
	data, err = io.ReadAll(io.LimitReader(body, maxSignatureBody+1))
	if err != nil {
		return nil, nil, false, err
	}
	if len(data) <= maxSignatureBody {
		_ = body.Close()
		return data, nil, true, nil
	}
	return data, &replayBody{Reader: io.MultiReader(bytes.NewReader(data), body), closer: body}, false, nil
}

type replayBody struct {
	io.Reader
	closer io.Closer
}

func (r *replayBody) Close() error { return r.closer.Close() }

func (t *thoughtSignatureTransport) recordSignatures(resp *http.Response) {
	data, rest, ok, err := readBounded(resp.Body)
	if err != nil {
		// A read error mid-body: hand the caller a body that reports it again
		// rather than a silently truncated one.
		resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), errReader{err}))
		return
	}
	if !ok {
		resp.Body = rest
		return
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	for _, r := range parseResponses(data) {
		for _, c := range r.Candidates {
			for _, p := range c.Content.Parts {
				if p.FunctionCall != nil && p.ThoughtSignature != "" {
					t.store.put(callKey(p.FunctionCall.Name, p.FunctionCall.Args), p.ThoughtSignature)
				}
			}
		}
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

type sigResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				FunctionCall *struct {
					Name string          `json:"name"`
					Args json.RawMessage `json:"args"`
				} `json:"functionCall"`
				ThoughtSignature string `json:"thoughtSignature"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// parseResponses accepts one response object or a JSON array of them.
func parseResponses(data []byte) []sigResponse {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		var many []sigResponse
		if json.Unmarshal(trimmed, &many) != nil {
			return nil
		}
		return many
	}
	var one sigResponse
	if json.Unmarshal(trimmed, &one) != nil {
		return nil
	}
	return []sigResponse{one}
}

// callKey is the function name plus the canonical JSON of its args (decoded and
// re-encoded, so key order and spacing do not matter).
func callKey(name string, args json.RawMessage) string {
	canon := "{}"
	if len(bytes.TrimSpace(args)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(args))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) == nil && v != nil {
			if out, err := json.Marshal(v); err == nil {
				canon = string(out)
			}
		}
	}
	return name + "\x00" + canon
}

// restoreSignatures returns req, or a clone with the signatures put back when at
// least one functionCall part in contents matches a recorded call. Anything it
// cannot parse or match goes out byte for byte as it came.
func (t *thoughtSignatureTransport) restoreSignatures(req *http.Request) *http.Request {
	if req.Body == nil || req.Body == http.NoBody {
		return req
	}
	data, rest, ok, err := readBounded(req.Body)
	if err != nil {
		req2 := req.Clone(req.Context())
		req2.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), errReader{err}))
		return req2
	}
	if !ok {
		req2 := req.Clone(req.Context())
		req2.Body = rest
		return req2
	}
	out, changed := t.rewriteContents(data)
	if !changed {
		out = data
	}
	req2 := req.Clone(req.Context())
	req2.Body = io.NopCloser(bytes.NewReader(out))
	req2.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(out)), nil }
	req2.ContentLength = int64(len(out))
	if req2.Header.Get("Content-Length") != "" {
		req2.Header.Set("Content-Length", strconv.Itoa(len(out)))
	}
	return req2
}

func (t *thoughtSignatureTransport) rewriteContents(data []byte) ([]byte, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return nil, false
	}
	var contents []json.RawMessage
	if json.Unmarshal(top["contents"], &contents) != nil {
		return nil, false
	}
	changed := false
	for i, rawContent := range contents {
		var content map[string]json.RawMessage
		var parts []json.RawMessage
		if json.Unmarshal(rawContent, &content) != nil || json.Unmarshal(content["parts"], &parts) != nil {
			continue
		}
		partsChanged := false
		for j, rawPart := range parts {
			var part map[string]json.RawMessage
			if json.Unmarshal(rawPart, &part) != nil || part["functionCall"] == nil || part["thoughtSignature"] != nil {
				continue
			}
			var call struct {
				Name string          `json:"name"`
				Args json.RawMessage `json:"args"`
			}
			if json.Unmarshal(part["functionCall"], &call) != nil {
				continue
			}
			sig, found := t.store.get(callKey(call.Name, call.Args))
			if !found {
				continue
			}
			quoted, _ := json.Marshal(sig)
			part["thoughtSignature"] = quoted
			if parts[j], _ = json.Marshal(part); parts[j] != nil {
				partsChanged = true
			}
		}
		if !partsChanged {
			continue
		}
		content["parts"], _ = json.Marshal(parts)
		contents[i], _ = json.Marshal(content)
		changed = true
	}
	if !changed {
		return nil, false
	}
	top["contents"], _ = json.Marshal(contents)
	out, err := json.Marshal(top)
	if err != nil {
		return nil, false
	}
	return out, true
}
