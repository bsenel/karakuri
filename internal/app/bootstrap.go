package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/config"
	domainagri "github.com/bsenel/karakuri/domains/agriculture"
	domainconsult "github.com/bsenel/karakuri/domains/consulting"
	domainhc "github.com/bsenel/karakuri/domains/healthcare"
	domainlegal "github.com/bsenel/karakuri/domains/legal"
	domainmech "github.com/bsenel/karakuri/domains/mechanical"
	domainsw "github.com/bsenel/karakuri/domains/software"
	domaintally "github.com/bsenel/karakuri/domains/tally"
	"github.com/bsenel/karakuri/internal/api"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	corememory "github.com/bsenel/karakuri/internal/core/memory"
	"github.com/bsenel/karakuri/internal/feature/audit"
	"github.com/bsenel/karakuri/internal/feature/container"
	"github.com/bsenel/karakuri/internal/feature/delegation"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	featurememory "github.com/bsenel/karakuri/internal/feature/memory"
	featurereport "github.com/bsenel/karakuri/internal/feature/report"
	"github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/llm"
	platmem "github.com/bsenel/karakuri/internal/platform/memory"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
	plattelemetry "github.com/bsenel/karakuri/internal/platform/telemetry"
	"github.com/bsenel/karakuri/internal/platform/tools"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"gorm.io/gorm"
)

// packWorkspaceMaxAge is how long the software pack keeps a worktree no
// "pass ended" or "objective ended" signal released, counted from its last use.
const packWorkspaceMaxAge = 24 * time.Hour

type Bootstrap struct {
	Config *config.Config
	App    *api.App
	Store  storage.StorageAdapter

	tools *tools.Registry
}

// Close releases what the server started outside its own goroutines: the MCP
// servers launched as subprocesses. Called once the HTTP server has stopped
// taking requests, so no tool call is in flight when they go.
func (b *Bootstrap) Close() {
	if b.tools != nil {
		b.tools.CloseMCP()
	}
}

func BootstrapServer(cfgPath string) (*Bootstrap, error) {
	// Installed first, so that warnings from the startup itself are exported
	// too (EB-006). The exporters are registered below, before the first flush.
	exporters := observability.NewExporterRegistry()
	otel := observability.NewOTel(exporters)
	observability.InstallLogHandler(otel)

	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Warn("config load failed, using defaults", "err", err)
		cfg = config.Default()
	}

	// Phase 31: the audit log has a declared retention floor. A retention
	// below it is refused here, before anything starts, the way a missing
	// signing key is — a misconfiguration is never silently exceeded.
	auditKeep, err := auditRetention(cfg.Audit.Retention)
	if err != nil {
		return nil, err
	}

	// Refused before anything starts, as a missing signing key is: there is no
	// unauthenticated scrape endpoint to fall back to (Phase 47 step 2).
	scrapeToken, err := metricsScrapeToken(cfg.Observability.Exporters)
	if err != nil {
		return nil, err
	}

	gormDB, err := db.Open(cfg.Database.Driver, cfg.Database.DSN)
	if err != nil {
		return nil, err
	}
	if err := db.RunMigrations(gormDB, cfg.Database.DSN); err != nil {
		return nil, err
	}
	store := storage.NewGORMStorage(gormDB)

	providers := llm.NewRegistry(cfg.Providers.Fallback)
	claude, err := llm.NewClaudeProvider(
		llm.WithCLIAllowedTools(cfg.Providers.ClaudeCLIAllowedTools),
		llm.WithClaudeModel(cfg.Providers.ClaudeModel))
	if err != nil {
		return nil, err
	}
	providers.Register(claude)
	if claude.UsingCLIFallback() {
		slog.Info("llm provider using CLI fallback", "provider", "claude", "reason", "ANTHROPIC_API_KEY unset; routing through `claude` CLI")
	}
	gemini := llm.NewGeminiProvider()
	providers.Register(gemini)
	if gemini.UsingCLIFallback() {
		slog.Info("llm provider using CLI fallback", "provider", "gemini", "reason", "GOOGLE_API_KEY/GOOGLE_AI_API_KEY unset; routing through `gemini` CLI")
	}
	providers.Register(llm.NewCursorProvider())
	providers.Register(llm.NewCopilotProvider())

	// Hoisted so api.NewApp can mount /metrics when prometheus is registered.
	var promExporter *observability.PrometheusExporter

	// registerRemote wraps a remote (network-backed) exporter in
	// RetryExporter so transient blips don't drop a batch.
	registerRemote := func(e observability.Exporter) {
		exporters.Register(observability.NewRetryExporter(e, observability.RetryConfig{}))
	}
	for _, ec := range cfg.Observability.Exporters {
		if !ec.Enabled {
			continue
		}
		switch ec.Name {
		case "local":
			// Local file writes are synchronous to disk — no retry wrapper.
			exporters.Register(localExporter(ec))
		case "aws":
			aws := observability.NewAWSExporter()
			if aws.Active() {
				registerRemote(aws)
			} else {
				slog.Warn("aws exporter declared but inactive — AWS_REGION not set or credentials missing")
			}
		case "datadog":
			dd := observability.NewDatadogExporter()
			if dd.Active() {
				registerRemote(dd)
			} else {
				slog.Warn("datadog exporter declared but inactive — DD_API_KEY not set")
			}
		case "newrelic":
			nr := observability.NewNewRelicExporter()
			if nr.Active() {
				registerRemote(nr)
			} else {
				slog.Warn("newrelic exporter declared but inactive — NEW_RELIC_LICENSE_KEY not set")
			}
		case "elasticsearch":
			es := observability.NewElasticsearchExporter()
			if es.Active() {
				registerRemote(es)
			} else {
				slog.Warn("elasticsearch exporter declared but inactive — ELASTICSEARCH_URL not set")
			}
		case "loki":
			lk := observability.NewLokiExporter()
			if lk.Active() {
				registerRemote(lk)
			} else {
				slog.Warn("loki exporter declared but inactive — LOKI_URL not set")
			}
		case "otlp":
			ot := observability.NewOTLPExporter()
			if ot.Active() {
				registerRemote(ot)
			} else {
				slog.Warn("otlp exporter declared but inactive — OTEL_EXPORTER_OTLP_ENDPOINT not set")
			}
		case "prometheus":
			promExporter = observability.NewPrometheusExporter()
			// Prometheus is always active once registered (scrape mode has no
			// credential requirement). Push mode adds an outbound POST that
			// gets the retry wrapper benefits via the chain like any other
			// remote, so we register the raw exporter and skip the wrapper.
			exporters.Register(promExporter)
		}
	}

	toolReg := tools.NewRegistryFromConfig(cfg.Tools)
	hub := event.NewHub()

	capReg := capability.NewRegistry()
	envReg := environment.NewRegistry()
	domReg := domain.NewRegistry()

	ctx := context.Background()

	// Register universal capabilities
	for _, cap := range capability.Universal {
		_ = capReg.Register(cap)
	}

	// Register domain packs. toolReg stays the orchestrator's own, for MCP
	// instances, health and reports; the software pack resolves its own.
	swPack := newSoftwarePack(cfg, store)
	tallyPack := domaintally.New()
	allPacks := []domain.Pack{
		swPack,
		domainagri.New(),
		domainconsult.New(),
		domainhc.New(),
		domainlegal.New(),
		domainmech.New(),
		tallyPack,
	}
	// A pack is first-party because a domains: entry registered it, under the
	// entry's ID (ADR 028 section a); its tools and templates come from its
	// manifest (Decision 5). config/default.yaml enables the software pack.
	manifests, activePacks := registerConfiguredPacks(ctx, cfg.Domains, allPacks, domReg)
	for _, pack := range activePacks {
		for _, factory := range pack.EnvironmentFactories() {
			_ = envReg.Register(factory)
		}
	}
	for _, cap := range manifests.Capabilities() {
		_ = capReg.Register(cap)
	}
	allTemplates := manifests.ObjectiveTemplates()
	slog.Info("domain packs registered from manifests", "packs", len(activePacks),
		"tools", len(manifests.Capabilities()), "templates", len(allTemplates),
		"agents", len(manifests.AgentDefinitions()), "hints", len(manifests.PlannerHints()))

	// Cross-pack capability/environment/agent collision audit (Phase 13).
	// Cross-domain objectives recruit from multiple packs in one loop; a
	// shared ID across packs would make agent/env resolution ambiguous.
	// Logged as WARN — operators may intentionally re-export an ID — but
	// surfaced loudly so it can't go unnoticed.
	if len(activePacks) >= 2 {
		for _, res := range conformance.CheckCrossPackCollisions(activePacks...) {
			if !res.Passed {
				slog.Warn("cross-pack conformance check failed", "check", res.Check, "msg", res.Message)
			}
		}
	}

	// Dangling-verifier audit (Phase 24). The per-pack check cannot resolve a
	// foreign domain — a pack is valid on its own (ADR 017) — so nothing
	// checked that a criterion's verifier is exported by a pack this
	// deployment actually enabled. A dangling one scores zero at verify with
	// no explanation; saying so at boot is cheaper than discovering it there.
	// WARN rather than fatal: an operator may be mid-rollout, and refusing to
	// start over a template naming a pack that is not enabled yet is worse.
	if len(activePacks) > 0 {
		for _, res := range conformance.CheckDanglingVerifiers(activePacks...) {
			if !res.Passed {
				slog.Warn("objective template references a verifier nothing exports",
					"check", res.Check, "msg", res.Message)
			}
		}
		// How each active template's author regards it, said once at boot so
		// the log answers "what was this deployment running, and how was it
		// classified". Reports only: an unclassified template is a pack
		// written before the field existed, and a typo is the pack author's
		// to fix; neither is a reason to refuse to start.
		for _, res := range conformance.CheckTemplateRisk(activePacks...) {
			switch {
			case !res.Passed:
				slog.Warn("objective template declares a risk that is not a risk class",
					"check", res.Check, "msg", res.Message)
			case res.Warning:
				slog.Warn("objective template is unclassified",
					"check", res.Check, "msg", res.Message)
			default:
				slog.Info("objective template risk",
					"check", res.Check, "msg", res.Message)
			}
		}
	}

	// Tools discovered from MCP servers (Phase 28).
	//
	// After the packs, and outside the loop over them, because they belong to no
	// pack: they were read off a server at boot rather than declared when a pack
	// was written, they are graded by no conformance suite, and the reserved
	// namespace is what tells them apart everywhere downstream (ADR 022).
	//
	// Registered here rather than discovered later because Factory.Serves is
	// reverse-indexed once at Register: an environment cannot grow a capability
	// after registration, so discovery has to have finished — which it has, in
	// tools.NewRegistryFromConfig above.
	for _, cap := range toolReg.MCPCapabilities() {
		if err := capReg.Register(cap); err != nil {
			slog.Warn("discovered MCP tool could not be registered", "capability", cap.ID, "err", err)
		}
	}
	for _, factory := range toolReg.MCPEnvironmentFactories() {
		if err := envReg.Register(factory); err != nil {
			slog.Warn("MCP environment could not be registered", "env_id", factory.EnvID, "err", err)
		}
	}
	for _, h := range toolReg.MCPHealth() {
		slog.Info("MCP instance", "instance", h.Name, "transport", h.Transport, "state", h.State,
			"server", h.Server, "protocol", h.ProtocolVersion, "path", h.ProtocolPath,
			"tools", h.Tools, "filtered", h.Filtered, "err", h.Error)
	}

	// Pick semantic backend per config. Only pgvector requires a non-default
	// constructor; the SQLite keyword fallback is the default path (nil here).
	var semanticBackend corememory.Memory
	if cfg.Memory.VectorBackend == "pgvector" {
		if cfg.Database.Driver != "postgres" {
			slog.Warn("memory.vector_backend=pgvector requires database.driver=postgres; falling back to SQLite keyword recall")
		} else {
			pgvec, err := platmem.NewSemanticMemoryPgVector(ctx, gormDB, cfg.Memory.EmbeddingDim)
			if err != nil {
				slog.Warn("pgvector backend init failed; falling back to SQLite keyword recall", "err", err)
			} else {
				semanticBackend = pgvec
				slog.Info("semantic memory backend: pgvector", "embedding_dim", cfg.Memory.EmbeddingDim)
			}
		}
	}

	var promHandler http.Handler
	if promExporter != nil {
		promHandler = promExporter
	}

	authDeps, issuer, err := buildAuth(ctx, gormDB, store, cfg)
	if err != nil {
		return nil, err
	}
	// A delegation that asks for Karakuri's own MCP tools holds a credential
	// signed by the keyring the API verifies with (Phase 34).
	swPack.AttachDelegationIssuer(delegationIssuer{issuer})

	quotaDeps, err := BuildQuota(ctx, gormDB, cfg, hub)
	if err != nil {
		return nil, err
	}

	// The read-only port through which Karakuri observes itself (Phase 22).
	// Wired on the registry so every environment factory receives it on its
	// BuildContext; every pack but karakuri's ignores it.
	envReg.SetTelemetry(plattelemetry.New(store, quotaDeps))

	// The one path the loop's tool calls take: the capability quota, the audit
	// row and the cost entry of every action, applied in one place (Phase 39
	// step 1).
	gw := gateway.New(store, quotaDeps, quotaDeps.Costs)
	// The software pack's tools answer through its in-binary server, only
	// when a domains: entry enabled the pack: its reads and verifiers (Phase
	// 39 step 3), its tools that write files (step 4) and every other
	// capability one of its environments serves (step 6).
	for _, pack := range activePacks {
		if pack.ID() != swPack.ID() {
			continue
		}
		// The pack keeps its own worktrees, keyed on each call's objective
		// and pass (Phase 39 step 4); one no signal released goes after a day
		// unused.
		workspaces := domainsw.NewWorkspaces(cfg.Git.RepoPath, packWorkspaceMaxAge, time.Now)
		server := swPack.MCPServer(twinBindings(store)).WithTelemetry(envReg.Telemetry()).WithWorkspaces(workspaces)
		// Every call the gateway routes carries a credential the server
		// checks before it acts (Phase 39 step 6), valid for the configured
		// call timeout.
		server = withCallCredentials(gw, server, issuer, cfg.Gateway.CallTimeout())
		if err := gw.ServePack(ctx, pack.ID(), server); err != nil {
			return nil, err
		}
	}

	// The tally pack's tools answer through its server too, only when enabled
	// (Phase 39 step 8).
	if err := serveTallyPack(ctx, gw, activePacks, tallyPack); err != nil {
		return nil, err
	}

	apiApp := api.NewApp(cfg, store, providers, toolReg, exporters, hub, otel, capReg, envReg, domReg, allTemplates, auditKeep, semanticBackend, promHandler, scrapeToken, authDeps, quotaDeps, gw,
		featurereport.WithProposalReader(streamPullRequests{store: store, tools: toolReg}),
		featurereport.WithQuotaReader(swPack.QuotaReader()))

	// The status reads the quota from the pack's own adapters: toolReg never
	// runs the coding agent. Set before the supervisor starts.
	apiApp.Reconcile.WithQuotaReader(swPack.QuotaReader())

	// Resume any non-completed loops left behind by a previous server process
	// (Phase 11). Failures are logged but don't block startup — a working
	// REST API is more valuable than a clean replay on a corrupt state row.
	if err := apiApp.Loop.ResumeStoredLoops(ctx); err != nil {
		slog.Warn("loop resume failed at startup", "err", err)
	}

	// Memory retention scheduler (Phase 13). Off by default; enable in config
	// once the operator has measured growth and decided on per-tier TTLs.
	if cfg.Memory.Retention.Enabled {
		startRetentionLoop(ctx, apiApp.Memory, cfg.Memory.Retention)
	}

	// Cost retention (Phase 18). One event per model call and per tool call
	// adds up, so raw rows age out while the daily rollup does not — a shorter
	// horizon costs the drill-down and not the totals.
	startCostRetention(ctx, quotaDeps, cfg.Quota.CostRetentionDays)

	// Audit retention (Phase 31). The sweep runs only when a horizon is
	// configured, and with the retention the startup check accepted, so the
	// service and the sweep cannot disagree with what was refused or allowed.
	startAuditRetention(ctx, audit.NewService(store, auditKeep), auditKeep)

	// Nothing reaches an exporter until something flushes the buffers
	// (Phase 29), so they drain on a tick rather than growing until exit.
	startTelemetryFlush(ctx, otel, 10*time.Second)

	// The supervisor that holds standing objectives at their declared state
	// (Phase 20). It does nothing on a deployment that has declared none, so
	// it starts by default; the config flag is the kill switch for a
	// deployment that wants the feature off outright.
	if cfg.Reconcile.IsEnabled() {
		apiApp.Reconcile.Start(ctx)
	} else {
		slog.Info("reconcile supervisor disabled by configuration",
			"note", "standing objectives keep their state and stop becoming due")
	}

	// The digest sender, which reports on what the supervisor did. Started
	// independently of it: the two have separate config blocks and separate
	// Enabled flags, and an operator who turns the supervisor off still wants
	// the morning brief covering the decisions waiting on them. It logs its
	// own refusal when disabled, which it is by default.
	apiApp.Reports.Start(ctx)

	return &Bootstrap{Config: cfg, App: apiApp, Store: store, tools: toolReg}, nil
}

// serveTallyPack serves the tally pack's server through the gateway when a
// domains: entry enabled the pack.
func serveTallyPack(ctx context.Context, gw *gateway.Gateway, active []domain.Pack, pack *domaintally.Pack) error {
	for _, p := range active {
		if p.ID() == pack.ID() {
			return gw.ServePack(ctx, pack.ID(), pack.MCPServer())
		}
	}
	return nil
}

// newSoftwarePack builds the software pack from the configuration. It resolves
// its adapters per tenant from cfg.Tools through its own resolver (Phase 39
// step 5), never through the orchestrator's tools.Registry.
func newSoftwarePack(cfg *config.Config, store storage.StorageAdapter) *domainsw.Pack {
	return domainsw.New().WithToolsConfig(cfg.Tools).WithOwnAuthors(cfg.OwnAuthors).WithReviewRoundLimit(cfg.ReviewRoundLimit).WithStorage(store)
}

// startCostRetention prunes raw cost events on a daily tick.
//
// Daily rather than hourly because the horizon is measured in days: sweeping
// twelve times between two cutoffs deletes nothing eleven of those times. The
// first sweep runs a minute after boot rather than a day later, so a deployment
// that has just lowered its retention sees the effect without waiting a day,
// and a restart loop cannot postpone pruning indefinitely.
//
// Zero retention keeps everything, which is why this is not gated on an
// Enabled flag: the horizon itself says whether to sweep.
func startCostRetention(ctx context.Context, deps karakuriquota.Deps, days int) {
	if days <= 0 {
		return
	}
	retention := time.Duration(days) * 24 * time.Hour
	slog.Info("cost event retention enabled",
		"days", days,
		"note", "the daily rollup is kept; only per-event rows are pruned")

	go func() {
		sweep := func() {
			n, err := deps.SweepCosts(ctx, retention, time.Now().UTC())
			if err != nil {
				slog.Warn("cost retention sweep failed", "err", err)
				return
			}
			if n > 0 {
				slog.Info("cost events pruned", "rows", n, "older_than_days", days)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
			sweep()
		}
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()
}

// auditRetention resolves the configured audit retention and checks it against
// the floor. A floor_days of 0 means the default audit.FloorDays, so the floor
// has one definition, in internal/feature/audit. A retention that fails
// audit.CheckRetention is returned as an `audit.retention` error, so the server
// refuses to start rather than run with an audit log it would prune too early.
func auditRetention(rc config.AuditRetentionConfig) (audit.Retention, error) {
	r := audit.Retention{FloorDays: rc.FloorDays, Days: rc.Days}
	if r.FloorDays == 0 {
		r.FloorDays = audit.FloorDays
	}
	if err := audit.CheckRetention(r); err != nil {
		return audit.Retention{}, fmt.Errorf("audit.retention: %w", err)
	}
	return r, nil
}

// metricsScrapeToken reads the bearer token /metrics requires from the variable
// an enabled prometheus exporter names in scrape_token_env. It returns "" when
// no prometheus exporter is enabled, and an error naming the setting when one is
// and there is no token to require.
func metricsScrapeToken(exporters []config.ExporterConfig) (string, error) {
	var token string
	for _, ec := range exporters {
		if !ec.Enabled || ec.Name != "prometheus" {
			continue
		}
		if ec.ScrapeTokenEnv == "" {
			return "", fmt.Errorf("observability.exporters: prometheus is enabled without scrape_token_env: name the environment variable holding the /metrics bearer token")
		}
		token = strings.TrimSpace(os.Getenv(ec.ScrapeTokenEnv))
		if token == "" {
			return "", fmt.Errorf("observability.exporters: prometheus scrape_token_env names %s, which is empty: set it to the /metrics bearer token", ec.ScrapeTokenEnv)
		}
	}
	return token, nil
}

// startAuditRetention prunes the audit log on a daily tick and reports whether
// a sweep was started.
//
// Daily for the reason startCostRetention is: the horizon is measured in days.
// The first sweep runs a minute after boot rather than a day later, so a
// restart loop cannot postpone pruning indefinitely.
//
// Zero days keeps everything, which is why this is not gated on an Enabled
// flag: the horizon itself says whether to sweep.
func startAuditRetention(ctx context.Context, svc *audit.Service, r audit.Retention) bool {
	if r.Days <= 0 {
		return false
	}
	slog.Info("audit log retention enabled",
		"days", r.Days,
		"floor_days", r.FloorDays)

	go func() {
		sweep := func() {
			n, err := svc.Prune(ctx, time.Now().UTC())
			if err != nil {
				slog.Warn("audit retention sweep failed", "err", err)
				return
			}
			slog.Info("audit rows pruned",
				"rows", n,
				"older_than_days", r.Days,
				"floor_days", r.FloorDays)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
			sweep()
		}
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}()
	return true
}

// localExporter builds the local file exporter one configuration entry asks
// for. A format the entry does not name is ndjson.
func localExporter(ec config.ExporterConfig) observability.Exporter {
	mfmt, lfmt := "ndjson", "ndjson"
	if v, ok := ec.Formats["metrics"]; ok {
		mfmt = v
	}
	if v, ok := ec.Formats["logs"]; ok {
		lfmt = v
	}
	// Not inherited from metrics: spans cannot be written as csv or parquet.
	sfmt := "ndjson"
	if v, ok := ec.Formats["spans"]; ok {
		sfmt = v
	}
	return observability.NewLocalFileExporter(ec.Path, mfmt, lfmt).
		WithSpansFormat(sfmt).
		WithRotation(ec.Rotation.MaxSizeMB, ec.Rotation.MaxAgeDays)
}

// startTelemetryFlush hands buffered metrics, logs and spans to the exporters
// on every tick, and once more when ctx is cancelled so shutdown does not drop
// the last interval. The final flush detaches from ctx's cancellation (keeping
// its values): ctx is already done by then, and a request made on it would
// fail before it left the process.
func startTelemetryFlush(ctx context.Context, o *observability.OTel, interval time.Duration) {
	if o == nil {
		return
	}
	slog.Info("telemetry flush enabled", "interval", interval)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_ = o.Flush(fctx)
				cancel()
				return
			case <-ticker.C:
				_ = o.Flush(ctx)
			}
		}
	}()
}

// startRetentionLoop launches a background goroutine that periodically calls
// MemoryService.RunRetention with the per-tier policies derived from config.
// The goroutine exits when ctx is cancelled (process shutdown).
func startRetentionLoop(ctx context.Context, memSvc *featurememory.Service, rc config.MemoryRetentionConfig) {
	interval := time.Duration(rc.IntervalMinutes) * time.Minute
	if interval <= 0 {
		interval = time.Hour
	}
	slog.Info("memory retention scheduler enabled",
		"interval_minutes", int(interval.Minutes()),
		"working_ttl_minutes", rc.WorkingTTLMinutes,
		"episodic_ttl_days", rc.EpisodicTTLDays,
		"semantic_ttl_days", rc.SemanticTTLDays,
		"semantic_min_score", rc.SemanticMinScore,
	)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				set := buildRetentionSet(rc)
				if err := memSvc.RunRetention(ctx, set); err != nil {
					slog.Warn("memory retention sweep failed", "err", err)
				}
			}
		}
	}()
}

// buildRetentionSet translates the static config into a per-tier policy at
// the moment of each sweep. Building it fresh on every tick is intentional —
// the "before" cutoffs must advance with wall time, not stay frozen at boot.
func buildRetentionSet(rc config.MemoryRetentionConfig) featurememory.RetentionPolicySet {
	now := time.Now().UTC()
	var set featurememory.RetentionPolicySet
	if rc.WorkingTTLMinutes > 0 {
		before := now.Add(-time.Duration(rc.WorkingTTLMinutes) * time.Minute)
		set.Working.Before = &before
	}
	if rc.EpisodicTTLDays > 0 {
		before := now.AddDate(0, 0, -rc.EpisodicTTLDays)
		set.Episodic.Before = &before
	}
	if rc.SemanticTTLDays > 0 {
		before := now.AddDate(0, 0, -rc.SemanticTTLDays)
		set.Semantic.Before = &before
	}
	if rc.SemanticMinScore > 0 {
		set.Semantic.MinScore = rc.SemanticMinScore
	}
	return set
}

func ConfigPath() string {
	if p := os.Getenv("KARAKURI_CONFIG"); p != "" {
		return p
	}
	return "config/default.yaml"
}

// BuildAuth assembles the authentication and authorization stack: the store on
// Karakuri's own database connection, the JWT keyring, the token service, and
// the enforcer that gates every /api/v1 route.
//
// Exported so the integration suite exercises this exact wiring rather than a
// parallel copy that could drift from what the server actually runs.
//
// Every failure here is fatal. There is no degraded mode — a Karakuri that
// cannot authorize requests must not serve them, and the most likely failure
// (no signing key configured) is precisely the one where continuing would mean
// running with predictable tokens.
func BuildAuth(ctx context.Context, gormDB *gorm.DB, store storage.StorageAdapter, cfg *config.Config) (api.AuthDeps, error) {
	deps, _, err := buildAuth(ctx, gormDB, store, cfg)
	return deps, err
}

// withCallCredentials sets both sides of the credential of a pack call (Phase
// 39 step 6): the gateway signs every call it routes with issuer, each
// credential valid for timeout, and the pack's server verifies an acting call
// through issuer. It returns the server to serve.
func withCallCredentials(gw *gateway.Gateway, server *domainsw.MCPServer, issuer *delegation.Issuer, timeout time.Duration) *domainsw.MCPServer {
	gw.WithCredentials(issuer, timeout)
	return server.WithCredentials(issuer)
}

// delegationIssuer adapts delegation.Issuer to the credential type the
// software pack declares, which cannot import the feature layer.
type delegationIssuer struct{ issuer *delegation.Issuer }

func (d delegationIssuer) Issue(ctx context.Context, twinID string, timeout time.Duration) (domainsw.DelegationCredential, error) {
	c, err := d.issuer.Issue(ctx, twinID, timeout)
	return domainsw.DelegationCredential(c), err
}

func (d delegationIssuer) Revoke(ctx context.Context, c domainsw.DelegationCredential) error {
	return d.issuer.Revoke(ctx, delegation.Credential(c))
}

// buildAuth is BuildAuth plus the delegation issuer, which shares the auth
// store, keyring and issuer/audience of the token service built here.
func buildAuth(ctx context.Context, gormDB *gorm.DB, store storage.StorageAdapter, cfg *config.Config) (api.AuthDeps, *delegation.Issuer, error) {
	deps, issuer, err := buildAuthStack(ctx, gormDB, store, cfg)
	if err != nil {
		return api.AuthDeps{}, nil, err
	}
	return deps, issuer, nil
}

func buildAuthStack(ctx context.Context, gormDB *gorm.DB, store storage.StorageAdapter, cfg *config.Config) (deps api.AuthDeps, issuer *delegation.Issuer, _ error) {
	authStore, err := karakuriauth.NewStore(gormDB)
	if err != nil {
		return api.AuthDeps{}, nil, err
	}
	if err := authStore.Migrate(ctx); err != nil {
		return api.AuthDeps{}, nil, fmt.Errorf("auth schema: %w", err)
	}

	keyring, err := karakuriauth.NewKeyring(cfg.Auth.JWT)
	if err != nil {
		return api.AuthDeps{}, nil, err
	}

	tokenCfg := auth.TokenConfig{
		Issuer:     cfg.Auth.JWT.Issuer,
		Audience:   cfg.Auth.JWT.Audience,
		AccessTTL:  cfg.Auth.JWT.AccessTTLDuration(),
		RefreshTTL: cfg.Auth.JWT.RefreshTTLDuration(),
	}
	tokens, err := auth.NewTokenService(authStore, authStore, keyring, tokenCfg)
	if err != nil {
		return api.AuthDeps{}, nil, fmt.Errorf("token service: %w", err)
	}
	issuer = delegation.NewIssuer(authStore, keyring, tokenCfg, store)

	catalog := karakuriauth.NewCatalog()
	if err := karakuriauth.Seed(ctx, authStore, tokens, catalog, cfg.Auth.Bootstrap); err != nil {
		return api.AuthDeps{}, nil, fmt.Errorf("seed auth model: %w", err)
	}

	// The container service resolves the org, team and project names in the
	// role map to IDs. It reads Karakuri's own tables, so it is built here
	// rather than passed in — nothing else in this function needs it.
	federation, err := karakuriauth.BuildFederation(ctx, cfg, authStore, container.NewService(store))
	if err != nil {
		return api.AuthDeps{}, nil, err
	}
	if federation.Enabled() {
		slog.Info("federated identity enabled", "provider", federation.Kind)
	}

	authorizer := auth.NewAuthorizer(authStore)
	enforcer := auth.NewEnforcer(authorizer)
	// Every denial lands in the same audit log as authority-bounds escalations,
	// so `krk audit --kind authz_denied` shows attempts alongside approvals.
	enforcer.OnDeny = karakuriauth.AuditDenial(store)
	enforcer.OnError = func(r *http.Request, err error) {
		slog.Error("authorization could not be evaluated",
			"path", karakuriauth.SanitizeLogValue(r.URL.Path), "err", err)
	}

	return api.AuthDeps{
		Store:      authStore,
		Tokens:     tokens,
		Authorizer: authorizer,
		Catalog:    catalog,
		Enforcer:   enforcer,
		Cookies:    karakuriauth.CookieConfig(cfg.Auth),
		Federation: federation,
	}, issuer, nil
}

// BuildQuota constructs the rate limiter and quota tiers from configuration.
//
// Exported alongside BuildAuth and for the same reason: the integration suite
// exercises this exact wiring rather than a parallel copy that could drift.
//
// Failures here are fatal. A limiter that cannot be built is one that would
// admit everything, and a deployment that asked for a limit and silently did
// not get one is worse off than one that never configured it — it believes it
// is protected.
func BuildQuota(ctx context.Context, gormDB *gorm.DB, cfg *config.Config, hub *event.Hub) (karakuriquota.Deps, error) {
	// The quota module shares the application's pool rather than opening its
	// own. The counters only need it on the SQL backend, but the overrides,
	// requests and cost ledger need it whichever backend is counting — an
	// approval and a spend report have to survive a restart on every
	// deployment, not only the ones that chose SQL for their rate limiter.
	var sqlDB *sql.DB
	if gormDB != nil {
		db, err := gormDB.DB()
		if err != nil {
			return karakuriquota.Deps{}, fmt.Errorf("quota: %w", err)
		}
		sqlDB = db
	}
	return karakuriquota.Build(ctx, cfg.Quota, sqlDB, hub)
}
