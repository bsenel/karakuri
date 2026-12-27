package observability

import (
	"bytes"
	"context"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// EB-006: nothing called OTel.RecordLog, so every exporter got an empty log
// batch and LocalFileExporter still created a 0-byte file for it.

// logCapture keeps the log records it is handed. It does not support spans.
type logCapture struct {
	noopExporter
	mu   sync.Mutex
	logs []LogRecord
}

func (c *logCapture) ExportLogs(_ context.Context, rs []LogRecord) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, rs...)
	return nil
}

// take returns the records captured so far and forgets them.
func (c *logCapture) take() []LogRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.logs
	c.logs = nil
	return out
}

func newLogOTel() (*OTel, *logCapture) {
	c := &logCapture{noopExporter: noopExporter{name: "logcapture"}}
	reg := NewExporterRegistry()
	reg.Register(c)
	return NewOTel(reg), c
}

func requireLog(t *testing.T, logs []LogRecord, message string) LogRecord {
	t.Helper()
	var got []LogRecord
	for _, r := range logs {
		if r.Message == message {
			got = append(got, r)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want exactly one exported log %q, got %d in %+v", message, len(got), logs)
	}
	return got[0]
}

func requireLabels(t *testing.T, r LogRecord, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got, ok := r.Labels[k]; !ok || got != v {
			t.Errorf("log %q: label %q = %q (present %v), want %q; labels %v", r.Message, k, got, ok, v, r.Labels)
		}
	}
}

func TestLogHandlerExportsWarnAndAbove(t *testing.T) {
	o, c := newLogOTel()
	logger := slog.New(NewLogHandler(slog.NewTextHandler(&bytes.Buffer{}, nil), o))

	logger.Info("info line", "k", "v")
	logger.Warn("warn line", "exporter", "local", "dropped", 3)
	logger.Error("error line", "err", os.ErrNotExist)
	flush(t, o)

	logs := c.take()
	warn := requireLog(t, logs, "warn line")
	if !strings.EqualFold(warn.Level, "warn") {
		t.Errorf("warn record Level = %q, want WARN", warn.Level)
	}
	requireLabels(t, warn, map[string]string{"exporter": "local", "dropped": "3"})
	if warn.Timestamp.IsZero() {
		t.Error("warn record has no timestamp")
	}

	errRec := requireLog(t, logs, "error line")
	if !strings.EqualFold(errRec.Level, "error") {
		t.Errorf("error record Level = %q, want ERROR", errRec.Level)
	}
	requireLabels(t, errRec, map[string]string{"err": os.ErrNotExist.Error()})

	if len(logs) != 2 {
		t.Errorf("exported %d logs, want only the WARN and the ERROR: %+v", len(logs), logs)
	}
}

// The wrapped handler's output, with and without the wrapper, is the same.
func TestLogHandlerPassesEveryRecordThrough(t *testing.T) {
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo} {
		t.Run(level.String(), func(t *testing.T) {
			opts := &slog.HandlerOptions{
				Level: level,
				ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
					if len(groups) == 0 && a.Key == slog.TimeKey {
						return slog.Attr{}
					}
					return a
				},
			}
			script := func(l *slog.Logger) {
				l.Debug("debug line", "a", 1)
				l.Info("info line", "a", 2)
				l.Warn("warn line", slog.Group("g", "a", 3))
				l.Error("error line")
				l.With("w", "1").WithGroup("grp").With("x", "2").Info("derived", "y", "3")
				l.Info("parent after derived")
			}

			var plain, wrapped bytes.Buffer
			o, _ := newLogOTel()
			script(slog.New(slog.NewTextHandler(&plain, opts)))
			script(slog.New(NewLogHandler(slog.NewTextHandler(&wrapped, opts), o)))

			if wrapped.String() != plain.String() {
				t.Errorf("wrapped handler output differs\nwithout wrapper:\n%s\nwith wrapper:\n%s", plain.String(), wrapped.String())
			}
		})
	}
}

// Groups are joined to the attribute key with dots, outermost first
// ("http.request.method"). An attribute added before a group is not prefixed.
func TestLogHandlerLabelsCarryWithAttrsAndGroups(t *testing.T) {
	o, c := newLogOTel()
	root := slog.New(NewLogHandler(slog.NewTextHandler(&bytes.Buffer{}, nil), o))

	derived := root.With("component", "api").WithGroup("http").With("route", "/x").WithGroup("request")
	derived.Warn("grouped", "method", "GET", slog.Group("peer", "ip", "10.0.0.1"))
	root.With("sibling", "1").Warn("sibling")
	root.Warn("root")
	flush(t, o)

	logs := c.take()
	grouped := requireLog(t, logs, "grouped")
	requireLabels(t, grouped, map[string]string{
		"component":            "api",
		"http.route":           "/x",
		"http.request.method":  "GET",
		"http.request.peer.ip": "10.0.0.1",
	})

	sibling := requireLog(t, logs, "sibling")
	requireLabels(t, sibling, map[string]string{"sibling": "1"})
	for _, r := range []LogRecord{sibling, requireLog(t, logs, "root")} {
		for _, k := range []string{"component", "http.route"} {
			if v, ok := r.Labels[k]; ok {
				t.Errorf("log %q carries label %q=%q of another logger", r.Message, k, v)
			}
		}
	}
	if v, ok := requireLog(t, logs, "root").Labels["sibling"]; ok {
		t.Errorf("root log carries the sibling logger's label: %q", v)
	}
}

func TestLocalFileExporterWritesNothingForAnEmptyBatch(t *testing.T) {
	ctx := context.Background()
	for _, fmtName := range []ExportFormat{FormatNDJSON, FormatJSON, FormatCSV, FormatParquet} {
		t.Run(string(fmtName), func(t *testing.T) {
			dir := t.TempDir()
			l := NewLocalFileExporter(dir, string(fmtName), string(fmtName))

			for name, err := range map[string]error{
				"ExportLogs(nil)":      l.ExportLogs(ctx, nil),
				"ExportLogs(empty)":    l.ExportLogs(ctx, []LogRecord{}),
				"ExportMetrics(nil)":   l.ExportMetrics(ctx, nil),
				"ExportMetrics(empty)": l.ExportMetrics(ctx, []MetricRecord{}),
			} {
				if err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
			for _, kind := range []string{"logs", "metrics"} {
				entries, err := os.ReadDir(filepath.Join(dir, kind))
				if err != nil && !os.IsNotExist(err) {
					t.Fatalf("read %s: %v", kind, err)
				}
				for _, e := range entries {
					t.Errorf("empty %s batch created %s/%s", kind, kind, e.Name())
				}
			}

			now := time.Now().UTC()
			if err := l.ExportLogs(ctx, []LogRecord{{Level: "WARN", Message: "m", Timestamp: now}}); err != nil {
				t.Fatalf("ExportLogs: %v", err)
			}
			if err := l.ExportMetrics(ctx, []MetricRecord{{Name: "n", Value: 1, Timestamp: now}}); err != nil {
				t.Fatalf("ExportMetrics: %v", err)
			}
			for _, kind := range []string{"logs", "metrics"} {
				var written int
				err := filepath.WalkDir(filepath.Join(dir, kind), func(_ string, d fs.DirEntry, err error) error {
					if err != nil || d.IsDir() {
						return err
					}
					info, err := d.Info()
					if err == nil && info.Size() > 0 {
						written++
					}
					return err
				})
				if err != nil || written != 1 {
					t.Errorf("non-empty %s batch: %d non-empty files (err %v), want 1", kind, written, err)
				}
			}
		})
	}
}

// saveDefaultLogger restores slog's default and the log package's output, which
// slog.SetDefault redirects and does not restore for the built-in handler.
func saveDefaultLogger(t *testing.T) {
	t.Helper()
	prev, w, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prev)
		log.SetOutput(w)
		log.SetFlags(flags)
	})
}

// exportSpans logs a WARN from inside Flush. With the handler installed as the
// default logger, that record must neither deadlock nor be lost.
func TestLogHandlerWarnDuringFlushIsExportedByTheNextFlush(t *testing.T) {
	o, c := newLogOTel()
	saveDefaultLogger(t)
	slog.SetDefault(slog.New(NewLogHandler(slog.NewTextHandler(&bytes.Buffer{}, nil), o)))

	_, span := o.Start(context.Background(), "dropped")
	span.End()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = o.Flush(context.Background())
		_ = o.Flush(context.Background())
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// A panic, not t.Fatal: the cleanup would block on the held lock.
		panic("Flush did not return within 5s: a WARN logged during Flush deadlocked")
	}

	warn := requireLog(t, c.take(), "exporter does not support spans; dropping them")
	requireLabels(t, warn, map[string]string{"exporter": "logcapture"})
}
