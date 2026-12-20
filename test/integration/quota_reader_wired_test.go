package integration_test

import (
	"reflect"
	"strings"
	"testing"
)

// Phase 53 step 2: a server built by BootstrapServer reads the quota windows
// through the software pack's reader, not the orchestrator's own registry,
// which never runs the coding agent. Unwired and nothing-seen both read
// unknown, so reflect reads which reader is set.
func TestReconcileServiceReadsTheSoftwarePacksQuota(t *testing.T) {
	t.Setenv(scrapeTokenVar, scrapeToken)
	b, err := bootstrapWithPrometheus(t, "      scrape_token_env: "+scrapeTokenVar)
	if err != nil {
		t.Fatalf("BootstrapServer: %v", err)
	}

	field := reflect.ValueOf(b.App.Reconcile).Elem().FieldByName("quotaReader")
	if !field.IsValid() {
		t.Fatal("reconcile.Service has no quotaReader field")
	}
	if field.IsNil() {
		t.Fatal("BootstrapServer leaves reconcile.Service.quotaReader nil: the status always says unknown")
	}
	reader := field.Elem().Type()
	for reader.Kind() == reflect.Pointer {
		reader = reader.Elem()
	}
	if !strings.HasSuffix(reader.PkgPath(), "/domains/software") {
		t.Errorf("the quota reader is a %s from %q, want the software pack's", reader, reader.PkgPath())
	}
}
