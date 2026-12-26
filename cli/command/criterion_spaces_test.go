package command

import (
	"net/http"
	"strings"
	"testing"
)

// Spaces after ';' and around '=' are the natural way to write the flag. A key
// sent as " kind" is one the server does not know, so it is dropped in silence.
func TestCriterionFlagAcceptsSpacesAroundThePairs(t *testing.T) {
	srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"obj_1"}`)

	runKrk(t, createArgs(apiURL, "--criterion",
		"id = p95; description = p95 latency stays low; kind=measured; op = >=; target= 250 ; required=false ; weight = 0.5")...)

	t.Logf("success_criteria sent: %s", srv.body["success_criteria"])
	requireCriteria(t, srv.sentCriteria(t), `[
	  {"id": "p95", "description": "p95 latency stays low", "kind": "measured",
	   "op": ">=", "target": 250, "required": false, "weight": 0.5}
	]`)
}

// A key of spaces only is an empty key.
func TestCriterionFlagRefusesABlankKey(t *testing.T) {
	srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"obj_1"}`)

	_, stderr, err := runKrkSplit(createArgs(apiURL, "--criterion", "id=p95;  =measured")...)

	if err == nil {
		t.Fatal("expected an error")
	}
	if seen := err.Error() + stderr; !strings.Contains(seen, "is not key=value") {
		t.Errorf("error %q does not say the token is not key=value", seen)
	}
	if srv.calls != 0 {
		t.Errorf("server got %d requests, want none", srv.calls)
	}
}
