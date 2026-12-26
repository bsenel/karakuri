package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/platform/observability"
)

// formats.spans in the local exporter's configuration reaches the exporter,
// and is ndjson when the entry does not name it.
func TestLocalExporterSpansFormat(t *testing.T) {
	for _, tt := range []struct {
		name    string
		formats map[string]string
		wantExt string // the spans file written; empty when refused
		wantErr string
	}{
		{name: "no formats", wantExt: "ndjson"},
		{name: "other formats only", formats: map[string]string{"metrics": "csv", "logs": "json"}, wantExt: "ndjson"},
		{name: "json", formats: map[string]string{"spans": "json"}, wantExt: "json"},
		{name: "csv", formats: map[string]string{"spans": "csv"}, wantErr: "csv"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			e := localExporter(config.ExporterConfig{Name: "local", Path: dir, Formats: tt.formats})
			se, ok := e.(observability.SpanExporter)
			if !ok {
				t.Fatal("the local exporter has no span support")
			}
			now := time.Now().UTC()
			err := se.ExportSpans(context.Background(), []observability.SpanRecord{{Name: "s", Start: now, End: now}})
			files, globErr := filepath.Glob(filepath.Join(dir, "spans", "*", "*"))
			if globErr != nil {
				t.Fatalf("glob: %v", globErr)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(strings.ToLower(err.Error()), tt.wantErr) {
					t.Errorf("error = %v, want one naming %q", err, tt.wantErr)
				}
				if len(files) != 0 {
					t.Errorf("want no span files, got %v", files)
				}
				return
			}
			if err != nil {
				t.Fatalf("export: %v", err)
			}
			if len(files) != 1 || filepath.Ext(files[0]) != "."+tt.wantExt {
				t.Errorf("span files = %v, want one .%s", files, tt.wantExt)
			}
		})
	}
}
