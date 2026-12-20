def sub(p, old, new):
    s = open(p).read()
    assert s.count(old) == 1, (p, old, s.count(old))
    open(p, 'w').write(s.replace(old, new))


def add_import(p, anchor):
    s = open(p).read()
    if '"github.com/bsenel/karakuri/internal/core/providerquota"' in s:
        return
    k = s.index(anchor)
    s = s[:k] + '"github.com/bsenel/karakuri/internal/core/providerquota"\n\t' + s[k:]
    open(p, 'w').write(s)


p = 'internal/core/providerquota/status.go'
sub(p, 'import "context"', 'import (\n\t"context"\n\t"errors"\n)')
sub(p, '''// ReadStatus makes a Status from what r says.
func ReadStatus(ctx context.Context, r Reader) Status {
	return Status{} // not implemented: Phase 53 step 2
}''', '''// ReadStatus makes a Status from what r says. A nil r, an error and an answer
// with no window are all unknown, with the reason, and never a share of 0.
func ReadStatus(ctx context.Context, r Reader) Status {
	unknown := func(reason string) Status { return Status{State: StateUnknown, Reason: reason} }
	if r == nil {
		return unknown("this deployment has nothing that reads the provider's quota")
	}
	windows, err := r.Windows(ctx)
	switch {
	case errors.Is(err, ErrUnsupported), err == nil && len(windows) == 0:
		return unknown("the provider has reported no quota window that still holds")
	case err != nil:
		return unknown("reading the quota: " + err.Error())
	}
	return Status{State: StateKnown, Windows: windows}
}''')

p = 'internal/feature/reconcile/service.go'
sub(p, "// WithQuotaReader sets what reads the provider's quota windows.",
    "// WithQuotaReader sets what reads the provider's quota windows. Call it before\n// the service is in use.")
sub(p, 'return s // not implemented: Phase 53 step 2', 's.quotaReader = r\n\treturn s')
sub(p, 'return providerquota.Status{} // not implemented: Phase 53 step 2',
    'return providerquota.ReadStatus(ctx, s.quotaReader)')

p = 'internal/api/handler/reconcile.go'
sub(p, '''	writeJSON(w, struct {
		State   reconcile.State     `json:"state"`
		History []reconcile.Outcome `json:"history"`
	}{State: st, History: history})''', '''	writeJSON(w, struct {
		State   reconcile.State      `json:"state"`
		History []reconcile.Outcome  `json:"history"`
		Quota   providerquota.Status `json:"quota"`
	}{State: st, History: history, Quota: h.Reconcile.Quota(r.Context())})''')
add_import(p, '"github.com/bsenel/karakuri/internal/')

p = 'internal/api/handler/mcp.go'
sub(p, 'and what each pass did.",',
    'and what each pass did, with the provider\'s quota windows (state unknown means not reported, never 0% used).",')
s = open(p).read()
i = s.index('Name:        "reconcile_status"')
j = s.index('Name:        "telemetry_read"')
seg = s[i:j]
end = '}{State: state, History: history}, nil'
b = seg.index(end)
a = seg.rindex('struct {', 0, b)
seg = seg[:a] + '''struct {
					State   reconcile.State      `json:"state"`
					History []reconcile.Outcome  `json:"history"`
					Quota   providerquota.Status `json:"quota"`
				}{State: state, History: history, Quota: h.Reconcile.Quota(ctx)}, nil''' + seg[b + len(end):]
open(p, 'w').write(s[:i] + seg + s[j:])
add_import(p, '"github.com/bsenel/karakuri/internal/')

p = 'internal/app/bootstrap.go'
sub(p, '	// Resume any non-completed loops left', '''	// The reconcile status reads the quota through the software pack, which is
	// what runs the coding agent; toolReg never does (Phase 53 step 2). Before
	// the supervisor starts.
	if slices.ContainsFunc(activePacks, func(p domain.Pack) bool { return p.ID() == swPack.ID() }) {
		apiApp.Reconcile.WithQuotaReader(swPack.QuotaReader())
	}

	// Resume any non-completed loops left''')
s = open(p).read()
if '\n\t"slices"\n' not in s:
    anchor = '\t"strings"\n' if '\t"strings"\n' in s else '\t"time"\n'
    sub(p, anchor, '\t"slices"\n' + anchor)

p = 'cli/command/standing.go'
sub(p, '''the two-tier split is working.`,
		Example: `  # The control loop and its last 20 passes''', '''the two-tier split is working.

The provider's quota windows are shown too: the used share and reset time of
each one. A state of unknown means nothing was reported, not that nothing is
used.`,
		Example: `  # The control loop and its last 20 passes''')

p = 'docs/openapi.yaml'
sub(p, '''            $ref: '#/components/schemas/ReconcileOutcome'
    ReportSchedule:''', '''            $ref: '#/components/schemas/ReconcileOutcome'
        quota:
          $ref: '#/components/schemas/QuotaStatus'
    ReportSchedule:''')

p = 'test/integration/openapi_schemas_test.go'
sub(p, '"QuotaRequest":            karakuriquota.Request{},\n',
    '"QuotaRequest":            karakuriquota.Request{},\n\t"QuotaStatus":             providerquota.Status{},\n')
sub(p, '"QuotaTier":               internalquota.Tier{},\n',
    '"QuotaTier":               internalquota.Tier{},\n\t"QuotaWindow":             providerquota.Window{},\n')
add_import(p, '"github.com/bsenel/karakuri/internal/core/reconcile"')
