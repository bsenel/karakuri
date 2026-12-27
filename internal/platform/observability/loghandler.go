package observability

import (
	"context"
	"log"
	"log/slog"
	"maps"
)

// LogHandler wraps a slog.Handler so that records at WARN and above also reach
// the exporters through OTel.RecordLog (EB-006). Every record the wrapped
// handler takes is passed on unchanged.
type LogHandler struct {
	next slog.Handler
	otel *OTel
	// labels holds the attributes added with With, already keyed by group.
	labels map[string]string
	// prefix is the open groups joined with dots, ending in a dot.
	prefix string
}

// NewLogHandler returns a LogHandler that hands records to next and records the
// WARN and ERROR ones on o.
func NewLogHandler(next slog.Handler, o *OTel) *LogHandler {
	return &LogHandler{next: next, otel: o, labels: map[string]string{}}
}

// InstallLogHandler puts a LogHandler around the default logger's handler.
// Installing again replaces the earlier LogHandler instead of stacking on it.
//
// The log package's output and flags are put back after slog.SetDefault, which
// points them at the new handler. Around slog's built-in handler, which writes
// through the log package, that would route a record back into itself and
// deadlock.
func InstallLogHandler(o *OTel) {
	next := slog.Default().Handler()
	if installed, ok := next.(*LogHandler); ok {
		next = installed.next
	}
	out, flags := log.Writer(), log.Flags()
	slog.SetDefault(slog.New(NewLogHandler(next, o)))
	log.SetOutput(out)
	log.SetFlags(flags)
}

func (h *LogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn || h.next.Enabled(ctx, level)
}

func (h *LogHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		labels := maps.Clone(h.labels)
		r.Attrs(func(a slog.Attr) bool {
			addLabel(labels, h.prefix, a)
			return true
		})
		h.otel.RecordLog(r.Level.String(), r.Message, labels)
	}
	if !h.next.Enabled(ctx, r.Level) {
		return nil
	}
	return h.next.Handle(ctx, r)
}

func (h *LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	derived := *h
	derived.next = h.next.WithAttrs(attrs)
	derived.labels = maps.Clone(h.labels)
	for _, a := range attrs {
		addLabel(derived.labels, h.prefix, a)
	}
	return &derived
}

func (h *LogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	derived := *h
	derived.next = h.next.WithGroup(name)
	derived.prefix = h.prefix + name + "."
	return &derived
}

// addLabel writes a under prefix, one label per leaf of a group.
func addLabel(labels map[string]string, prefix string, a slog.Attr) {
	v := a.Value.Resolve()
	if v.Kind() == slog.KindGroup {
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, member := range v.Group() {
			addLabel(labels, prefix, member)
		}
		return
	}
	if a.Key != "" {
		labels[prefix+a.Key] = v.String()
	}
}
