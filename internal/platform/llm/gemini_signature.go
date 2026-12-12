package llm

import "net/http"

const signatureCapacity = 512

type signatureStore struct{}

func (signatureStore) len() int { return 0 }

// thoughtSignatureTransport is a stub in the red commit of phase 43 step 2: it
// passes every request through. The real one follows in the next commit.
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

func (t *thoughtSignatureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.base.RoundTrip(req)
}
