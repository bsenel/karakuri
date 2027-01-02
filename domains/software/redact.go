package software

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// redactedText is what a configured secret is replaced with.
const redactedText = "[redacted]"

// redactor takes every secret configured for the pack's slots out of what the
// pack hands back: results, observations, events and errors (Phase 39 step 5,
// slice S3). It takes out every tenant's secret and every instance's own,
// whichever tenant called, since a backend may answer one tenant's call with
// another's value.
//
// It matches a secret only as configured. Every adapter of the slots the pack
// uses sends its credential as a plain header value (read on 2026-11-29), so
// no encoded form is listed. What it does not cover: a secret the backend or a
// command sends back transformed in a way not listed here (encoded, split,
// reversed), and the memory of the one process that holds the configuration
// (ADR 028, section e).
//
// Its list is never logged nor returned, and its String form prints no value.
type redactor struct {
	// secrets are the configured values, longest first so a secret that
	// holds another is taken out whole.
	secrets []string
	// inJSON is each secret as it appears inside a JSON string, to tell
	// whether a value's encoding holds one.
	inJSON   []string
	replacer *strings.Replacer
}

// newRedactor collects every non-empty credential option of every instance,
// and of every tenant of it, in the slots tenantResolver builds. It returns nil
// when there is none, and a nil redactor passes everything through.
func newRedactor(cfg config.ToolsConfig) *redactor {
	seen := map[string]bool{}
	add := func(opts map[string]any) {
		for _, k := range credentialOptions {
			if s, ok := opts[k].(string); ok && strings.TrimSpace(s) != "" {
				seen[s] = true
			}
		}
	}
	for _, slot := range []config.SlotConfig{cfg.VersionControl, cfg.ProjectMgmt, cfg.Messaging, cfg.CLIAgents, cfg.Observability} {
		for _, inst := range slot.Instances {
			add(inst.Options)
			tenants, _ := inst.Options["tenants"].(map[string]any)
			for _, t := range tenants {
				if opts, ok := t.(map[string]any); ok {
					add(opts)
				}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	r := &redactor{}
	for s := range seen {
		r.secrets = append(r.secrets, s)
	}
	sort.Slice(r.secrets, func(i, j int) bool {
		if len(r.secrets[i]) != len(r.secrets[j]) {
			return len(r.secrets[i]) > len(r.secrets[j])
		}
		return r.secrets[i] < r.secrets[j]
	})
	pairs := make([]string, 0, 2*len(r.secrets))
	for _, s := range r.secrets {
		pairs = append(pairs, s, redactedText)
		enc, _ := encodeJSON(s)
		r.inJSON = append(r.inJSON, strings.TrimSuffix(strings.TrimPrefix(string(enc), `"`), `"`))
	}
	r.replacer = strings.NewReplacer(pairs...)
	return r
}

// String keeps the list out of any log line or error that formats the
// redactor.
func (r *redactor) String() string { return "redactor" }

// GoString does the same for %#v.
func (r *redactor) GoString() string { return "redactor" }

// encodeJSON is v's JSON encoding without HTML escaping, as the comparison
// with inJSON needs.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (r *redactor) text(s string) string {
	if r == nil {
		return s
	}
	return r.replacer.Replace(s)
}

func (r *redactor) holdsText(s string) bool {
	for _, secret := range r.secrets {
		if strings.Contains(s, secret) {
			return true
		}
	}
	return false
}

// holds reports whether v holds a secret: in its JSON encoding, or in its
// printed form when it has none.
func (r *redactor) holds(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return r.holdsText(t)
	case []byte:
		return r.holdsText(string(t))
	}
	raw, err := encodeJSON(v)
	if err != nil {
		return r.holdsText(fmt.Sprint(v))
	}
	for _, s := range r.inJSON {
		if bytes.Contains(raw, []byte(s)) {
			return true
		}
	}
	return false
}

// value is v with every secret taken out. A value that holds none is returned
// as it is, Go type included; one that does is rebuilt, a type the redactor
// does not walk through its JSON form.
func (r *redactor) value(v any) any {
	if r == nil || !r.holds(v) {
		return v
	}
	switch t := v.(type) {
	case string:
		return r.text(t)
	case []byte:
		return []byte(r.text(string(t)))
	case []string:
		out := make([]string, len(t))
		for i, s := range t {
			out[i] = r.text(s)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = r.value(x)
		}
		return out
	case map[string]any:
		return r.stateMap(t)
	}
	raw, err := encodeJSON(v)
	if err != nil {
		return r.text(fmt.Sprint(v))
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return r.text(fmt.Sprint(v))
	}
	return r.value(generic)
}

// stateMap is m with every secret taken out of its keys and values; m itself
// when it holds none.
func (r *redactor) stateMap(m map[string]any) map[string]any {
	if r == nil || m == nil || !r.holds(m) {
		return m
	}
	out := make(map[string]any, len(m))
	for k, x := range m {
		out[r.text(k)] = r.value(x)
	}
	return out
}

// err is err with every secret taken out of its text; errors.Is and errors.As
// still reach the cause through scrubbedError.
func (r *redactor) err(err error) error {
	if r == nil || err == nil || !r.holdsText(err.Error()) {
		return err
	}
	return &scrubbedError{text: r.text(err.Error()), cause: err}
}

// result cleans every text field of res. Success, Trust, ArtifactSHAs,
// Measurements and AgentRuns are left as they are: the last holds counts and
// the names of a configured adapter and model.
func (r *redactor) result(res environment.ActionResult) environment.ActionResult {
	if r == nil {
		return res
	}
	res.Error = r.text(res.Error)
	res.StateDelta = r.stateMap(res.StateDelta)
	if v := res.BoundsViolation; v != nil && (r.holdsText(v.Reason) || r.holds(v.Refs)) {
		res.BoundsViolation = &environment.BoundsViolation{Reason: r.text(v.Reason), Refs: r.value(v.Refs).([]string)}
	}
	return res
}

// observation cleans State and the delivered work's text. Version, Trust and
// the delivered SHAs are left as they are.
func (r *redactor) observation(obs environment.Observation) environment.Observation {
	if r == nil {
		return obs
	}
	obs.State = r.stateMap(obs.State)
	if r.holds(obs.Delivered) {
		delivered := make([]environment.DeliveredWork, len(obs.Delivered))
		for i, d := range obs.Delivered {
			delivered[i] = environment.DeliveredWork{Ref: r.text(d.Ref), Where: r.text(d.Where), SHAs: d.SHAs}
		}
		obs.Delivered = delivered
	}
	return obs
}

// redactedEnv is the outermost wrapper of every environment the pack builds
// when it resolves secrets per tenant. No environment of the pack implements
// an optional interface the loop asserts (environment.ToolSource, read on
// 2026-11-29), so the wrapper exposes Environment alone.
type redactedEnv struct {
	environment.Environment
	r *redactor
}

func (e *redactedEnv) Observe(ctx context.Context, q environment.ObservationQuery) (environment.Observation, error) {
	obs, err := e.Environment.Observe(ctx, q)
	return e.r.observation(obs), e.r.err(err)
}

func (e *redactedEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	res, err := e.Environment.Act(ctx, a)
	return e.r.result(res), e.r.err(err)
}

// Subscribe forwards every event with its kind and delta cleaned, until the
// inner channel closes or ctx is done.
func (e *redactedEnv) Subscribe(ctx context.Context, f environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	in, err := e.Environment.Subscribe(ctx, f)
	if in == nil {
		return nil, e.r.err(err)
	}
	out := make(chan environment.EnvironmentEvent)
	go func() {
		defer close(out)
		for {
			select {
			case ev, ok := <-in:
				if !ok {
					return
				}
				ev.Kind = e.r.text(ev.Kind)
				ev.Delta = e.r.stateMap(ev.Delta)
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, e.r.err(err)
}

func (e *redactedEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	snap, err := e.Environment.Snapshot(ctx)
	snap.State = e.r.stateMap(snap.State)
	return snap, e.r.err(err)
}

// redactFactories makes a redactedEnv the outermost wrapper of what each
// factory builds, and cleans a build error.
func redactFactories(factories []environment.Factory, r *redactor) []environment.Factory {
	if r == nil {
		return factories
	}
	for i := range factories {
		build := factories[i].Build
		factories[i].Build = func(ctx environment.BuildContext) (environment.Environment, error) {
			env, err := build(ctx)
			if env != nil {
				env = &redactedEnv{Environment: env, r: r}
			}
			return env, r.err(err)
		}
	}
	return factories
}
