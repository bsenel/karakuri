package command

import (
	"strings"
	"testing"
)

// A mistyped --kind would match nothing and read as an empty log.
func TestAuditRefusesAnUnknownKind(t *testing.T) {
	srv, apiURL := startAuditServer(t)

	_, _, err := runKrkSplit("--api-url", apiURL, "audit", "--kind", "escalaton")
	if err == nil || !strings.Contains(err.Error(), `--kind "escalaton"`) || !strings.Contains(err.Error(), "escalation") {
		t.Errorf("error = %v, want the typo and the accepted kinds", err)
	}
	if srv.path != "" {
		t.Errorf("server saw %s, want no request", srv.path)
	}
}

// Every kind the server records is sent, including those the help once lacked.
func TestAuditSendsEveryKnownKind(t *testing.T) {
	srv, apiURL := startAuditServer(t)

	for _, kind := range auditKinds {
		if _, stderr, err := runKrkSplit("--api-url", apiURL, "audit", "--kind", kind); err != nil {
			t.Fatalf("--kind %s: %v\n%s", kind, err, stderr)
		}
		if got := srv.query.Get("kind"); got != kind {
			t.Errorf("kind = %q, want %q", got, kind)
		}
	}
}
