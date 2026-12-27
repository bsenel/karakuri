package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/telemetry"
)

// The span tests reach ExportSpans through spanExporterFor, as OTel.Flush
// does, so an exporter the flush would skip fails here too.
func exportSpans(t *testing.T, e Exporter, spans []SpanRecord) error {
	t.Helper()
	se, ok := spanExporterFor(e)
	if !ok {
		t.Fatalf("spanExporterFor rejects the %q exporter: it has no span support", e.Name())
	}
	return se.ExportSpans(context.Background(), spans)
}

// spanFiles lists every file under <dir>/spans, whatever its date.
func spanFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(dir, "spans"), func(path string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk spans: %v", err)
	}
	return files
}

// readNDJSONSpans decodes every line of every span file under dir.
func readNDJSONSpans(t *testing.T, dir string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, f := range spanFiles(t, dir) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			var rec map[string]any
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatalf("%s: line is not a JSON object: %v\n%.200s", f, err, line)
			}
			out = append(out, rec)
		}
	}
	return out
}

func spanNames(records []map[string]any) map[string]int {
	names := map[string]int{}
	for _, r := range records {
		name, _ := r["name"].(string)
		names[name]++
	}
	return names
}

func testSpan(name string) SpanRecord {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return SpanRecord{
		TraceID: "0af7651916cd43dd8448eb211c80319c",
		SpanID:  "b7ad6b7169203331",
		Name:    name,
		Kind:    SpanKindInternal,
		Start:   start,
		End:     start.Add(time.Second),
	}
}

func TestLocalFileExporter_SpanSupport(t *testing.T) {
	e := NewLocalFileExporter(t.TempDir(), "ndjson", "ndjson")
	if _, ok := spanExporterFor(e); !ok {
		t.Fatal("spanExporterFor rejects the local exporter")
	}
}

func TestLocalFileExporter_WritesOneNDJSONLinePerSpan(t *testing.T) {
	dir := t.TempDir()
	e := NewLocalFileExporter(dir, "ndjson", "ndjson").WithSpansFormat("ndjson")

	parent := testSpan("invoke_agent")
	parent.End = parent.Start.Add(1500 * time.Millisecond)
	child := testSpan("chat")
	child.SpanID = "00f067aa0ba902b7"
	child.ParentSpanID = parent.SpanID
	child.Kind = SpanKindClient
	child.Start = parent.Start.Add(100 * time.Millisecond)
	child.End = child.Start.Add(250 * time.Millisecond)
	child.Attributes = []telemetry.Attribute{
		{Key: "model", Value: "m-1"},
		{Key: "tokens", Value: 42},
		{Key: "cached", Value: true},
	}
	child.Status = SpanStatus{Code: StatusError, Description: "boom"}

	if err := exportSpans(t, e, []SpanRecord{parent, child}); err != nil {
		t.Fatalf("export: %v", err)
	}

	want := filepath.Join(dir, "spans", time.Now().Format("2006-01-02"), "spans-00001.ndjson")
	if files := spanFiles(t, dir); len(files) != 1 || files[0] != want {
		t.Fatalf("span files = %v, want [%s]", files, want)
	}
	recs := readNDJSONSpans(t, dir)
	if len(recs) != 2 {
		t.Fatalf("got %d lines, want 2", len(recs))
	}

	for i, tc := range []struct {
		span       SpanRecord
		durationMS float64
	}{{parent, 1500}, {child, 250}} {
		got := recs[i]
		for key, val := range map[string]any{
			"trace_id":    tc.span.TraceID,
			"span_id":     tc.span.SpanID,
			"name":        tc.span.Name,
			"kind":        float64(tc.span.Kind),
			"duration_ms": tc.durationMS,
		} {
			if got[key] != val {
				t.Errorf("line %d: %s = %#v, want %#v", i+1, key, got[key], val)
			}
		}
		for key, val := range map[string]time.Time{"start": tc.span.Start, "end": tc.span.End} {
			s, _ := got[key].(string)
			if at, err := time.Parse(time.RFC3339Nano, s); err != nil || !at.Equal(val) {
				t.Errorf("line %d: %s = %#v, want %s", i+1, key, got[key], val.Format(time.RFC3339Nano))
			}
		}
	}

	// A root span has no parent: the key is absent or empty.
	if p, ok := recs[0]["parent_span_id"]; ok && p != "" {
		t.Errorf("root parent_span_id = %#v, want none", p)
	}
	if recs[1]["parent_span_id"] != parent.SpanID {
		t.Errorf("child parent_span_id = %#v, want %q", recs[1]["parent_span_id"], parent.SpanID)
	}

	attrs, _ := recs[1]["attributes"].(map[string]any)
	for key, val := range map[string]any{"model": "m-1", "tokens": float64(42), "cached": true} {
		if attrs[key] != val {
			t.Errorf("attributes[%s] = %#v, want %#v", key, attrs[key], val)
		}
	}
	status, _ := recs[1]["status"].(map[string]any)
	if status["code"] != float64(StatusError) || status["description"] != "boom" {
		t.Errorf("status = %#v, want code %d and description boom", recs[1]["status"], StatusError)
	}
}

func TestLocalFileExporter_AppendsSpansNDJSON(t *testing.T) {
	dir := t.TempDir()
	e := NewLocalFileExporter(dir, "ndjson", "ndjson")
	for _, batch := range [][]SpanRecord{{testSpan("first"), testSpan("second")}, {testSpan("third")}} {
		if err := exportSpans(t, e, batch); err != nil {
			t.Fatalf("export: %v", err)
		}
	}
	names := spanNames(readNDJSONSpans(t, dir))
	for _, name := range []string{"first", "second", "third"} {
		if names[name] != 1 {
			t.Errorf("span %q read back %d times, want 1", name, names[name])
		}
	}
}

// Every .json file must stay one valid JSON array, and the second batch must
// not overwrite the first.
func TestLocalFileExporter_KeepsEverySpanInJSON(t *testing.T) {
	dir := t.TempDir()
	e := NewLocalFileExporter(dir, "ndjson", "ndjson").WithSpansFormat("json")
	for _, batch := range [][]SpanRecord{{testSpan("first"), testSpan("second")}, {testSpan("third")}} {
		if err := exportSpans(t, e, batch); err != nil {
			t.Fatalf("export: %v", err)
		}
	}
	var all []map[string]any
	for _, f := range spanFiles(t, dir) {
		if filepath.Ext(f) != ".json" {
			t.Errorf("unexpected span file %s", f)
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		var recs []map[string]any
		if err := json.Unmarshal(data, &recs); err != nil {
			t.Fatalf("%s is not a JSON array: %v", f, err)
		}
		all = append(all, recs...)
	}
	names := spanNames(all)
	for _, name := range []string{"first", "second", "third"} {
		if names[name] != 1 {
			t.Errorf("span %q read back %d times, want 1", name, names[name])
		}
	}
}

func TestLocalFileExporter_RollsSpansOverSizeLimit(t *testing.T) {
	dir := t.TempDir()
	e := NewLocalFileExporter(dir, "ndjson", "ndjson").WithRotation(1, 0)

	batch := make([]SpanRecord, 100)
	for i := range batch {
		batch[i] = testSpan("big")
		batch[i].Attributes = []telemetry.Attribute{{Key: "pad", Value: strings.Repeat("x", 1024)}}
	}
	// Over 100 KiB a batch, so 20 batches pass 1 MiB.
	const batches = 20
	for i := 0; i < batches; i++ {
		if err := exportSpans(t, e, batch); err != nil {
			t.Fatalf("export %d: %v", i, err)
		}
	}
	if files := spanFiles(t, dir); len(files) < 2 {
		t.Errorf("want at least 2 rolled files, got %v", files)
	}
	if got := len(readNDJSONSpans(t, dir)); got != batches*len(batch) {
		t.Errorf("read back %d spans, want %d", got, batches*len(batch))
	}
}

func TestLocalFileExporter_PrunesOldSpanDirs(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "spans", "2020-01-01")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatalf("mkdir old: %v", err)
	}
	if err := os.WriteFile(filepath.Join(old, "spans-00001.ndjson"), []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("seed old: %v", err)
	}
	e := NewLocalFileExporter(dir, "ndjson", "ndjson").WithRotation(0, 7)
	if err := exportSpans(t, e, []SpanRecord{testSpan("new")}); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("expected old dir to be pruned, still exists: %v", err)
	}
}

func TestLocalFileExporter_RefusesUnsupportedSpanFormats(t *testing.T) {
	for _, format := range []string{"csv", "parquet"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			e := NewLocalFileExporter(dir, "ndjson", "ndjson").WithSpansFormat(format)
			err := exportSpans(t, e, []SpanRecord{testSpan("s")})
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), format) {
				t.Errorf("error = %v, want one naming %q", err, format)
			}
			if files := spanFiles(t, dir); len(files) != 0 {
				t.Errorf("want no span files, got %v", files)
			}
		})
	}
}

func TestFlushWritesSpansToLocalExporter(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	dir := t.TempDir()
	reg := NewExporterRegistry()
	reg.Register(NewLocalFileExporter(dir, "ndjson", "ndjson"))
	reg.Register(&noopExporter{name: "metrics-only"})
	o := NewOTel(reg)

	for i := 0; i < 2; i++ {
		ctx, parent := o.Start(context.Background(), "parent")
		_, child := o.Start(ctx, "child")
		child.End()
		parent.End()
		flush(t, o)
	}

	logs := buf.String()
	if strings.Contains(logs, "exporter=local") {
		t.Errorf("the local exporter was warned about:\n%s", logs)
	}
	if got := strings.Count(logs, "does not support spans"); got != 1 {
		t.Errorf("want 1 warning, for metrics-only, got %d:\n%s", got, logs)
	}
	names := spanNames(readNDJSONSpans(t, dir))
	if names["parent"] != 2 || names["child"] != 2 {
		t.Errorf("read back spans %v, want 2 of parent and 2 of child", names)
	}
}
