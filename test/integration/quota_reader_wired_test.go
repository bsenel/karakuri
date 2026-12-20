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
	wantSoftwareQuotaReader(t, "reconcile.Service", b.App.Reconcile)
}

// The digest reads the same quota as the reconcile status.
func TestReportServiceReadsTheSoftwarePacksQuota(t *testing.T) {
	t.Setenv(scrapeTokenVar, scrapeToken)
	b, err := bootstrapWithPrometheus(t, "      scrape_token_env: "+scrapeTokenVar)
	if err != nil {
		t.Fatalf("BootstrapServer: %v", err)
	}
	wantSoftwareQuotaReader(t, "report.Service", b.App.Reports)
}

// wantSoftwareQuotaReader checks that service's quotaReader is the software
// pack's.
func wantSoftwareQuotaReader(t *testing.T, name string, service any) {
	t.Helper()
	field := reflect.ValueOf(service).Elem().FieldByName("quotaReader")
	if !field.IsValid() {
		t.Fatalf("%s has no quotaReader field", name)
	}
	if field.IsNil() {
		t.Fatalf("BootstrapServer leaves %s.quotaReader nil: the quota always reads unknown", name)
	}
	reader := field.Elem().Type()
	for reader.Kind() == reflect.Pointer {
		reader = reader.Elem()
	}
	if !strings.HasSuffix(reader.PkgPath(), "/domains/software") {
		t.Errorf("%s reads the quota from a %s of %q, want the software pack's", name, reader, reader.PkgPath())
	}
}
