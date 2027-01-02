package command

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A refused event stream must carry the server's reason and say what to do
// next, not only a status code.
func TestStreamSSEErrorShowsReasonAndNextStep(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "objective obj-1 not found", http.StatusNotFound)
	}))
	defer srv.Close()

	err := streamSSE(srv.URL+"/objectives/obj-1/events", "", "obj-1")
	if err == nil {
		t.Fatal("expected an error for a 404 event stream")
	}
	for _, want := range []string{"status 404", "objective obj-1 not found", "krk objective list"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

// A refused twin is the server's reason and the flags to check, not a JSON
// parse error of its plain-text body, and krk auto goes no further.
func TestAutoRefusedTwinSaysWhichFlagsToCheck(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusInternalServerError, `invalid domain "robot"`)

	printed, err := runKrkCapturingStdout(t, "--api-url", apiURL, "auto", "--domain", "robot")
	if err == nil {
		t.Fatalf("krk auto on a refused twin succeeded, want an error\n%s", printed)
	}
	for _, want := range []string{"create twin:", `invalid domain "robot"`, "HTTP 500", "--kind (person, team or organization)", "krk domain list"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "invalid character") {
		t.Errorf("error %q is a JSON parse error, not the server's reason", err)
	}
	if srv.requests != 1 {
		t.Errorf("server saw %d requests, want only the refused twin", srv.requests)
	}
}

func TestStreamSSEUnreachableNamesFlag(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	err := streamSSE(url+"/objectives/obj-1/events", "", "obj-1")
	if err == nil {
		t.Fatal("expected an error for a closed server")
	}
	for _, want := range []string{"cannot connect to the event stream", "--api-url"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

// The end of the stream is not the end of watching, and a stream that broke is
// an error rather than a close.
func TestStreamSSEEndSaysWatchingGoesOn(t *testing.T) {
	const stop = "krk objective pause obj-1"
	if got := streamEndMessage("Interrupted.", "obj-1"); !strings.Contains(got, "stays") || !strings.Contains(got, stop) {
		t.Errorf("interrupt message %q does not say the objective stays and how to stop", got)
	}

	for name, tc := range map[string]struct {
		line   string
		broken bool
	}{
		"closed": {line: "data: hi\n"},
		"broken": {line: "data: hi\n", broken: true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.broken {
					// More is declared than sent, so the read ends early.
					w.Header().Set("Content-Length", "1000")
				}
				_, _ = w.Write([]byte(tc.line))
			}))
			defer srv.Close()

			err := streamSSE(srv.URL, "", "obj-1")
			if !tc.broken {
				if err != nil {
					t.Errorf("a closed stream returned %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "event stream broke") || !strings.Contains(err.Error(), stop) {
				t.Errorf("error = %v, want a broken stream naming %q", err, stop)
			}
		})
	}
}
