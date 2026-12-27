package observability

import (
	"context"
	"log/slog"
)

// LogHandler wraps a slog.Handler so that records at WARN and above also reach
// the exporters through OTel.RecordLog (EB-006).
//
// Stub: the behaviour is not implemented yet.
type LogHandler struct{}

// NewLogHandler returns a LogHandler that hands records to next and records the
// WARN and ERROR ones on o.
func NewLogHandler(next slog.Handler, o *OTel) *LogHandler { return &LogHandler{} }

func (h *LogHandler) Enabled(context.Context, slog.Level) bool  { return false }
func (h *LogHandler) Handle(context.Context, slog.Record) error { return nil }
func (h *LogHandler) WithAttrs([]slog.Attr) slog.Handler        { return h }
func (h *LogHandler) WithGroup(string) slog.Handler             { return h }
