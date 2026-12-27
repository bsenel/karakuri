package api

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/api/handler"
	"github.com/bsenel/karakuri/internal/api/middleware"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	corememory "github.com/bsenel/karakuri/internal/core/memory"
	coreobjective "github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/feature/artifact"
	"github.com/bsenel/karakuri/internal/feature/audit"
	"github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/feature/container"
	"github.com/bsenel/karakuri/internal/feature/eval"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
	"github.com/bsenel/karakuri/internal/feature/memory"
	"github.com/bsenel/karakuri/internal/feature/objective"
	featurereconcile "github.com/bsenel/karakuri/internal/feature/reconcile"
	featurereport "github.com/bsenel/karakuri/internal/feature/report"
	"github.com/bsenel/karakuri/internal/feature/research"
	"github.com/bsenel/karakuri/internal/feature/twin"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	karakuriweb "github.com/bsenel/karakuri/web"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type App struct {
	Router *chi.Mux
	Loop   featureloop.Service // exposed so bootstrap can call ResumeStoredLoops post-construction
	Memory *memory.Service     // exposed so bootstrap can drive the retention scheduler
	// Reconcile is exposed so bootstrap can start the supervisor, for the
	// same reason Loop and Memory are: it owns a goroutine whose lifetime is
	// the process's, not a request's.
	Reconcile *featurereconcile.Service
	// Reports is the digest sender, exposed for the same reason.
	Reports *featurereport.Service
}

// AuthDeps carries the authentication and authorization wiring built by
// internal/app.Bootstrap. It is a struct rather than four more positional
// parameters because they always travel together.
type AuthDeps struct {
	Store      auth.Store
	Tokens     *auth.TokenService
	Authorizer *auth.StoreAuthorizer
	Catalog    *auth.Catalog
	Enforcer   *auth.Enforcer
	Cookies    auth.CookieConfig

	// Federation is the configured identity provider, or a zero value when
	// none is. It is never nil.
	Federation *karakuriauth.Federation
}

// Resolver authenticates a request from its access token: the Authorization
// header for API clients, or the access cookie for browsers.
//
// There is deliberately no query-parameter fallback. EventSource cannot set a
// header, which is the usual reason to allow one, but it does send cookies —
// so the cookie covers SSE too, without writing a credential into URLs that
// end up in access logs, proxy logs and Referer headers.
func (d AuthDeps) Resolver() auth.TokenResolver {
	local := auth.NewJWTResolver(d.Tokens, karakuriauth.AccessCookieName)
	external := d.Federation.Resolver()
	if external == nil {
		return local
	}
	// Local first: it is a signature check against a key already in memory,
	// while the federated one may reach for a key set over the network. The
	// chain continues past a failed verification precisely so a
	// provider-issued token — which is also a bearer token, and which the
	// local resolver will reject — still reaches the resolver that can verify
	// it. See auth.ChainResolver.
	return auth.ChainResolver{local, external}
}

// requireScrapeToken admits only requests carrying `Authorization: Bearer
// <token>`. An empty token admits nothing.
func requireScrapeToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func NewApp(
	cfg *config.Config,
	store storage.StorageAdapter,
	providers *llm.Registry,
	toolReg *tools.Registry,
	exporters *observability.ExporterRegistry,
	hub *event.Hub,
	otel *observability.OTel,
	capReg *capability.Registry,
	envReg *environment.Registry,
	domReg *domain.Registry,
	templates []coreobjective.Template,
	auditKeep audit.Retention, // the resolved audit retention the export reports
	semanticBackend corememory.Memory, // optional override; nil → default SQLite keyword
	prometheusHandler http.Handler, // optional; mounted at /metrics behind scrapeToken when non-nil
	scrapeToken string, // the bearer token /metrics requires
	authDeps AuthDeps,
	quotaDeps karakuriquota.Deps,
	gw *gateway.Gateway, // the one path the loop's tool calls take (Phase 39 step 1)
	reportOpts ...featurereport.Option, // how the digest reaches the forge; none leaves it blind
) *App {
	var memSvc *memory.Service
	if semanticBackend != nil {
		memSvc = memory.NewServiceWithSemantic(store, cfg.Memory.SemanticTopK, semanticBackend)
	} else {
		memSvc = memory.NewService(store, cfg.Memory.SemanticTopK)
	}
	twinSvc := twin.NewService(store, hub)
	containerSvc := container.NewService(store)
	// Objectives inherit their twin's containers, so a grant on an organisation
	// reaches the work being done in it and not only the twins themselves.
	objSvc := objective.NewService(store).WithContainers(containerSvc)
	if capReg != nil {
		// Criteria are checked against the verifiers they name when the
		// objective is created, not when the loop first fails to settle them.
		objSvc.WithVerifiers(capReg)
	}
	for _, t := range templates {
		objSvc.RegisterTemplate(t)
	}
	cpSvc := checkpoint.NewService(store, hub)
	artSvc := artifact.NewService(store)
	resSvc := research.NewService(toolReg, artSvc)
	// A nil *OTel stays a nil interface, so the constructors fall back to the
	// noop tracer instead of calling Start on a nil pointer.
	var tracer telemetry.Tracer
	if otel != nil {
		tracer = otel
	}
	agentFactory := platformagent.NewFactory(providers, hub, otel, tracer).WithModelCallRecorder(store)
	loopSvc := featureloop.NewService(store, agentFactory, capReg, envReg, memSvc, cpSvc, artSvc, hub, otel, domReg, quotaDeps, gw, tracer, cfg.Reconcile.CheckpointTTLDuration(), cfg.Loop.MaxParallelActions, cfg.Loop.ReasonTimeout())
	// Closes the cycle: the loop raises checkpoints, and resolving one has to
	// reach back into the loop that is blocked on it. Constructor injection
	// cannot express that in either direction, so the second edge is wired
	// here, immediately after both services exist.
	cpSvc.SetResumer(loopSvc)
	reconcileSvc := featurereconcile.NewService(store, loopSvc, envReg, domReg, cpSvc, hub, quotaDeps, featurereconcile.Config{
		Tick:               cfg.Reconcile.TickDuration(),
		MaxConcurrent:      cfg.Reconcile.MaxConcurrent,
		LeaseTTL:           cfg.Reconcile.LeaseTTLDuration(),
		BreakerFailures:    cfg.Reconcile.BreakerFailures,
		StallReconciles:    cfg.Reconcile.StallReconciles,
		DefaultMinInterval: cfg.Reconcile.DefaultMinIntervalDuration(),
		MaxBackoff:         cfg.Reconcile.MaxBackoffDuration(),

		QuotaReservePriority:     cfg.Reconcile.QuotaReservePriority,
		QuotaProjectionMargin:    cfg.Reconcile.QuotaProjectionMargin,
		QuotaShortWindowMaxShare: cfg.Reconcile.QuotaShortWindowMaxShare,
		QuotaCheckpointAfter:     cfg.Reconcile.QuotaCheckpointAfterDuration(),
	})
	// A checkpoint carries an expiry with checkpoint_ttl set, and a quota
	// checkpoint always does. With neither, the tick stays exactly the tick it
	// was.
	if cfg.Reconcile.CheckpointTTLDuration() > 0 || cfg.Reconcile.QuotaCheckpointAfterDuration() > 0 {
		reconcileSvc.WithCheckpointSweeper(cpSvc)
	}
	// A resumed pass reads its stream's line of work from the forge bound to the twin.
	reconcileSvc.WithResumeReader(featurereconcile.NewResumeReader(store, domReg.PlannedRef,
		func(ctx context.Context, obj coreobjective.Objective) versioncontrol.VersionControlAdapter {
			if obj.TwinID != "" && toolReg != nil {
				if t, err := store.GetTwin(ctx, obj.TwinID); err == nil {
					if a, ok := toolReg.VC.Resolve(t.AdapterBindings["versioncontrol"]); ok {
						return a
					}
				}
			}
			return versioncontrol.NewNoOp()
		}))

	reportSvc := featurereport.NewService(store, toolReg, agentFactory, quotaDeps, featurereport.Config{
		Enabled:  cfg.Reports.Enabled,
		Tick:     cfg.Reports.TickDuration(),
		LeaseTTL: cfg.Reports.LeaseTTLDuration(),
	}, reportOpts...)

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(middleware.Logging)
	r.Use(middleware.SecurityHeaders)
	// 1 MiB request-body ceiling. Every handler decodes small JSON documents;
	// nothing legitimately posts more than this. See SECURITY_AUDIT.md F-05.
	r.Use(middleware.MaxBytes(1 << 20))
	// Authentication is scoped to /api/v1 only — the SPA itself (HTML + assets)
	// is public so unauthenticated visitors can reach the login screen.

	// Prometheus scrape endpoint at /metrics, mounted at the router root
	// outside the /api/v1 login: a scraper holds no account, so it presents the
	// scrape token instead (Phase 47 step 2).
	if prometheusHandler != nil {
		r.Handle("/metrics", requireScrapeToken(scrapeToken, prometheusHandler))
	}

	// require is the per-route permission gate. Every /api/v1 route below is
	// wrapped in one; the readable form of this mapping — and what the
	// integration suite walks to assert 200/403 per role — is
	// internal/auth.Routes().
	require := func(action auth.Action, resource auth.ResourceFunc) func(http.Handler) http.Handler {
		return authDeps.Enforcer.Require(action, resource)
	}
	// scoped attaches the containers a resource belongs to, so a binding on an
	// org or a team covers what is inside it. A resource in no container gets
	// no labels and decides exactly as it did before containers existed, which
	// is why every route can carry this without a flag.
	scoped := func(inner auth.ResourceFunc) auth.ResourceFunc {
		return karakuriauth.Scoped(containerSvc, inner)
	}
	// Twin routes also resolve the twin's owner so owner_equals conditions can
	// fire; one read per request, confined to routes that actually name a twin.
	ownedTwin := scoped(karakuriauth.OwnedTwinResource(store))
	twinRes := scoped(karakuriauth.TwinResource)
	objectiveRes := scoped(karakuriauth.ObjectiveResource)
	// List routes are the one place a collection ref carries the caller's own
	// containers, so a team-scoped binding can reach GET /twins at all. Which
	// rows come back is then the handler's filter, not this check.
	twinList := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionTwinRead, karakuriauth.TwinResource)
	objectiveList := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionObjectiveRead, karakuriauth.ObjectiveResource)
	// Routes whose real subject arrives in the body: the gate here answers "do
	// you hold this permission anywhere", and the handler re-checks against the
	// container or scope the request actually names. Without this a principal
	// bound to one organisation could not create a team inside it, because the
	// collection ref is "container:*" and no container-scoped binding matches
	// that.
	containerWrite := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionContainerWrite, karakuriauth.CollectionResource("container"))
	bindingWrite := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionAuthWrite, karakuriauth.CollectionResource("auth"))
	// Quota self-service and the spend report are the same shape: the subject
	// is a stored request or a set of containers, neither of which a URL-shaped
	// check can see, so the gate carries the caller's own containers and the
	// handler decides the rest.
	quotaAsk := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionQuotaRequest, karakuriauth.CollectionResource("quota"))
	quotaList := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionQuotaRead, karakuriauth.CollectionResource("quota"))
	quotaDecide := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionQuotaApprove, karakuriauth.CollectionResource("quota"))
	costRead := karakuriauth.ScopedCollection(authDeps.Authorizer,
		karakuriauth.ActionCostRead, karakuriauth.CollectionResource("cost"))
	containerRes := karakuriauth.ContainerResource(containerSvc)

	healthH := &handler.HealthHandler{Providers: providers, Tools: toolReg, Exporters: exporters, Sections: cfg.HealthDetails()}
	twinH := &handler.TwinHandler{Twins: twinSvc, Scopes: authDeps.Authorizer}
	objH := &handler.ObjectiveHandler{Objectives: objSvc, Scopes: authDeps.Authorizer}
	loopH := &handler.LoopHandler{
		Loop: loopSvc, Store: store, Reconcile: reconcileSvc,
		Authorizer: authDeps.Authorizer, Containers: containerSvc,
	}
	recH := &handler.ReconcileHandler{Reconcile: reconcileSvc, Store: store}
	repH := &handler.ReportHandler{Reports: reportSvc}
	cpH := &handler.CheckpointHandler{Checkpoints: cpSvc}
	artH := &handler.ArtifactHandler{Artifacts: artSvc}
	memH := &handler.MemoryHandler{Memory: memSvc}
	domH := &handler.DomainHandler{Domains: domReg, Capabilities: capReg, Servers: gw}
	resH := &handler.ResearchHandler{Research: resSvc}
	evtH := &handler.EventsHandler{
		Hub:        hub,
		Scopes:     authDeps.Authorizer,
		Containers: containerSvc,
	}
	auditExport := audit.NewExporter(store, auditKeep, templates)
	audH := &handler.AuditHandler{Store: store, Export: auditExport}
	evalH := &handler.EvalHandler{Scopes: authDeps.Authorizer}
	// Calibration judges each objective with the agent the loop would use, and
	// records what it spends. The probe below only decides availability: with
	// no provider able to build an agent, the route answers 503 rather than
	// scoring every checkpoint as a judge error.
	if _, err := agentFactory.New(context.Background(), coreagent.Definition{
		ID:                "karakuri-judge-probe",
		Name:              "Judge",
		Domain:            "universal",
		ReasoningStrategy: coreagent.ReasoningReAct,
	}); err == nil {
		evalH.Calibrator = eval.NewService(store, eval.LoopJudge(agentFactory, domReg), quotaDeps.Costs)
	} else {
		slog.Warn("judge calibration disabled", "err", err)
	}
	// Karakuri as an MCP server (Phase 28). Read and propose only, and no
	// permission model of its own: each tool declares the action the REST route
	// answering the same question declares. See ADR 022.
	mcpH := &handler.MCPHandler{
		Objectives: objSvc,
		Reports:    reportSvc,
		Reconcile:  reconcileSvc,
		Telemetry:  envReg.Telemetry(),
		// The audit tools read through what the audit routes read through.
		Audit:       store,
		AuditExport: auditExport,
		// And the checkpoint and cost tools through what cpH and quotaH do.
		Checkpoints: cpSvc,
		Quota:       quotaDeps,
		Enforcer:    authDeps.Enforcer,
		Scopes:      authDeps.Authorizer,
		Containers:  containerSvc,
		// The same gateway the loop's actions take (Phase 39 step 1).
		Gateway: gw,
	}
	callH := &handler.ModelCallHandler{Store: store, Scopes: authDeps.Authorizer}
	contH := &handler.ContainerHandler{Containers: containerSvc, Authorizer: authDeps.Authorizer}
	quotaH := &handler.QuotaHandler{
		Quota:      quotaDeps,
		Authorizer: authDeps.Authorizer,
		Scopes:     authDeps.Authorizer,
		Containers: containerSvc,
	}
	authH := &handler.AuthHandler{
		Store:      authDeps.Store,
		Tokens:     authDeps.Tokens,
		Authorizer: authDeps.Authorizer,
		Catalog:    authDeps.Catalog,
		Cookies:    authDeps.Cookies,
		Containers: containerSvc,
	}
	ssoH := &handler.SSOHandler{
		Federation:        authDeps.Federation,
		Tokens:            authDeps.Tokens,
		Cookies:           authDeps.Cookies,
		InsecureAllowHTTP: cfg.Auth.Cookies.InsecureAllowHTTP,
	}

	// The public /auth/* routes have no principal to key the quota limiter on,
	// so they get an IP-keyed brake against credential brute-force and spraying.
	// See SECURITY_AUDIT.md F-03. 10 attempts/min with a burst of 20 admits an
	// interactive user retrying a typo while denying an automated attacker.
	loginLimiter := middleware.NewIPRateLimiter(10, 20)

	r.Route("/api/v1", func(r chi.Router) {
		// Public: a load balancer and the SPA's login screen both need to
		// reach a server they cannot yet authenticate against.
		r.Get("/health", healthH.ServeHTTP)

		// Public credential-bearing routes: the credential *is* the request, so
		// requiring a credential to reach them would be circular. They are
		// rate-limited by client IP because there is no principal to key on.
		r.Group(func(r chi.Router) {
			r.Use(loginLimiter.Middleware)
			r.Post("/auth/token", authH.Token)
			r.Post("/auth/refresh", authH.Refresh)

			// Federated login, for the same reason. These are mounted whatever
			// the configured provider is: with none, they answer 404 rather
			// than vanishing, so a misconfigured client gets an explanation
			// instead of a route that silently does not exist.
			r.Get("/auth/sso/config", ssoH.Config)
			r.Method(http.MethodGet, "/auth/sso/login", ssoH.Login())
			r.Method(http.MethodGet, "/auth/sso/callback", ssoH.Callback())
			r.Post("/auth/sso/exchange", ssoH.Exchange)
			r.Method(http.MethodGet, "/auth/saml/metadata", ssoH.Metadata())
			r.Method(http.MethodPost, "/auth/saml/acs", ssoH.ACS())
		})

		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(authDeps.Resolver()))
			// After Authenticate, because the limiter keys on the principal;
			// before the permission gates, because refusing on rate is cheaper
			// than resolving a policy — and a caller who is over their limit
			// should get the same answer whether or not they would have been
			// allowed through.
			r.Use(quotaDeps.Limiter())

			// Available to any authenticated principal: reading your own
			// identity and ending your own session need no permission.
			r.Get("/auth/me", authH.Me)
			r.Post("/auth/revoke", authH.Revoke)

			// What the server runs with is told only to a login. domain:read is
			// a catalogue permission every built-in role holds.
			r.With(require(karakuriauth.ActionDomainRead, nil)).Get("/health/details", healthH.Details)

			r.Route("/auth", func(r chi.Router) {
				r.With(require(karakuriauth.ActionAuthRead, nil)).Get("/users", authH.ListUsers)
				r.With(require(karakuriauth.ActionAuthWrite, nil)).Post("/users", authH.CreateUser)
				r.With(require(karakuriauth.ActionAuthWrite, nil)).Delete("/users/{id}", authH.DeleteUser)
				r.With(require(karakuriauth.ActionAuthRead, nil)).Get("/bindings", authH.ListBindings)
				r.With(require(karakuriauth.ActionAuthWrite, bindingWrite)).Post("/bindings", authH.CreateBinding)
				// Revoking is bounded by the same rule as granting, re-checked
				// in the handler against the scope the binding actually names.
				r.With(require(karakuriauth.ActionAuthWrite, bindingWrite)).Delete("/bindings/{id}", authH.DeleteBinding)
				r.With(require(karakuriauth.ActionAuthRead, nil)).Get("/roles", authH.ListRoles)
				r.With(require(karakuriauth.ActionAuthRead, nil)).Get("/policies", authH.ListPolicies)
				r.With(require(karakuriauth.ActionAuthRead, nil)).Get("/catalog", authH.ListCatalog)
				r.With(require(karakuriauth.ActionAuthRead, nil)).Post("/check", authH.Check)
			})

			r.Route("/twins", func(r chi.Router) {
				r.With(require(karakuriauth.ActionTwinCreate, nil)).Post("/", twinH.Create)
				r.With(require(karakuriauth.ActionTwinRead, twinList)).Get("/", twinH.List)
				r.With(require(karakuriauth.ActionTwinRead, ownedTwin)).Get("/{id}", twinH.Get)
				r.With(require(karakuriauth.ActionTwinUpdate, ownedTwin)).Put("/{id}", twinH.Update)
				r.With(require(karakuriauth.ActionTwinBind, ownedTwin)).Put("/{id}/bindings", twinH.SetBindings)
				r.With(require(karakuriauth.ActionTwinRead, twinRes)).Get("/{id}/events", evtH.StreamTwin)
			})

			r.Route("/objectives", func(r chi.Router) {
				r.With(require(karakuriauth.ActionObjectiveCreate, nil)).Post("/", objH.Create)
				r.With(require(karakuriauth.ActionObjectiveRead, objectiveList)).Get("/", objH.List)
				r.With(require(karakuriauth.ActionObjectiveRead, nil)).Get("/templates", objH.ListTemplates)
				r.With(require(karakuriauth.ActionObjectiveRead, objectiveRes)).Get("/{id}", objH.Get)
				r.With(require(karakuriauth.ActionObjectiveUpdate, objectiveRes)).Post("/{id}/status", objH.UpdateStatus)
				r.With(require(karakuriauth.ActionObjectiveUpdate, objectiveRes)).Put("/{id}/criteria/{criterion_id}/baseline", objH.SetBaseline)
				r.With(require(karakuriauth.ActionObjectiveUpdate, objectiveRes)).Put("/{id}/criteria/{criterion_id}/target", objH.SetTarget)
				r.With(require(karakuriauth.ActionObjectiveRead, objectiveRes)).Get("/{id}/events", evtH.StreamObjective)

				// Standing objectives (Phase 20). Declaring is its own
				// permission: a one-shot objective spends what one run costs
				// and stops, while a standing one spends on a cadence
				// indefinitely. Pausing is a third, deliberately easier to
				// hold than declaring — the person who can see something is
				// wrong at 3am is not always the one who started it.
				r.With(require(karakuriauth.ActionObjectiveRead, objectiveRes)).Get("/{id}/reconcile", recH.Get)
				r.With(require(karakuriauth.ActionObjectiveDeclare, objectiveRes)).Put("/{id}/standing", recH.Declare)
				r.With(require(karakuriauth.ActionObjectiveDeclare, objectiveRes)).Delete("/{id}/standing", recH.Undeclare)
				r.With(require(karakuriauth.ActionObjectiveReconcile, objectiveRes)).Post("/{id}/reconcile", recH.Trigger)
				r.With(require(karakuriauth.ActionObjectivePause, objectiveRes)).Post("/{id}/pause", recH.Pause)
				r.With(require(karakuriauth.ActionObjectivePause, objectiveRes)).Post("/{id}/resume", recH.Resume)
			})

			r.Route("/loops", func(r chi.Router) {
				r.With(require(karakuriauth.ActionLoopStart, nil)).Post("/", loopH.Start)
				r.With(require(karakuriauth.ActionLoopRead, karakuriauth.LoopResource)).Get("/{id}/status", loopH.Status)
				r.With(require(karakuriauth.ActionLoopResume, karakuriauth.LoopResource)).Post("/{id}/resume", loopH.Resume)
				r.With(require(karakuriauth.ActionLoopStop, karakuriauth.LoopResource)).Post("/{id}/stop", loopH.Stop)
			})
			// No route-level permission: stop-all checks each run on its own,
			// loop:stop on each loop and objective:pause on each objective, so
			// a caller scoped to one objective pauses that one only (Phase 37
			// step 4).
			r.Post(karakuriauth.StopAllPath, loopH.StopAll)

			r.Route("/checkpoints", func(r chi.Router) {
				r.With(require(karakuriauth.ActionCheckpointRead, nil)).Get("/", cpH.ListPending)
				r.With(require(karakuriauth.ActionCheckpointRead, karakuriauth.CheckpointResource)).Get("/{id}", cpH.Get)
				r.With(require(karakuriauth.ActionCheckpointResolve, karakuriauth.CheckpointResource)).Post("/{id}/resolve", cpH.Resolve)
			})

			r.Route("/artifacts", func(r chi.Router) {
				r.With(require(karakuriauth.ActionArtifactRead, nil)).Get("/", artH.List)
				r.With(require(karakuriauth.ActionArtifactWrite, nil)).Post("/", artH.Write)
				r.With(require(karakuriauth.ActionArtifactRead, karakuriauth.ArtifactResource)).Get("/{sha}", artH.Get)
				r.With(require(karakuriauth.ActionArtifactRead, karakuriauth.ArtifactResource)).Get("/{sha}/diff/{other}", artH.Diff)
			})

			r.Route("/memory", func(r chi.Router) {
				r.With(require(karakuriauth.ActionMemoryWrite, nil)).Post("/store", memH.Store)
				r.With(require(karakuriauth.ActionMemoryRead, nil)).Post("/recall", memH.Recall)
				r.With(require(karakuriauth.ActionMemoryForget, nil)).Post("/forget", memH.Forget)
			})

			r.Route("/quota", func(r chi.Router) {
				r.With(require(karakuriauth.ActionQuotaRead, nil)).Get("/", quotaH.Config)
				r.With(require(karakuriauth.ActionQuotaRead, nil)).Get("/usage", quotaH.Usage)
				// Resetting somebody's counters is an operator override, not an
				// ordinary operation.
				r.With(require(karakuriauth.ActionQuotaAdmin, nil)).Post("/reset", quotaH.Reset)
				// Self-service (Phase 18). The gate answers "may you ask",
				// "may you decide", "may you list"; *which* subject and which
				// rows are the handler's, because the subject arrives inside a
				// stored request rather than in the URL. All three carry the
				// caller's own containers for the same reason container writes
				// do: the collection ref is "quota:*", which no binding scoped
				// to an organisation matches.
				r.With(require(karakuriauth.ActionQuotaRequest, quotaAsk)).Post("/requests", quotaH.SubmitRequest)
				r.With(require(karakuriauth.ActionQuotaRead, quotaList)).Get("/requests", quotaH.ListRequests)
				r.With(require(karakuriauth.ActionQuotaApprove, quotaDecide)).Post("/requests/{id}/decide", quotaH.Decide)
				// The limits themselves (Phase 19). Reading is quota:read like
				// the rest; writing is quota:admin and deliberately unscoped —
				// approving a raise for a twin you administer is a tenant
				// decision, and moving the ceiling for everybody is not.
				// The raises in force, filtered to the subjects the caller
				// could have approved for.
				r.With(require(karakuriauth.ActionQuotaRead, quotaList)).Get("/overrides", quotaH.Overrides)
				r.With(require(karakuriauth.ActionQuotaApprove, quotaDecide)).Delete("/overrides/{subject}/{name}", quotaH.RevokeOverride)
				r.With(require(karakuriauth.ActionQuotaRead, quotaList)).Get("/tiers", quotaH.Tiers)
				r.With(require(karakuriauth.ActionQuotaAdmin, nil)).Put("/tiers/{name}", quotaH.SetTier)
				r.With(require(karakuriauth.ActionQuotaAdmin, nil)).Delete("/tiers/{name}", quotaH.ResetTier)
			})

			// The tenancy tree. Every mutation is re-checked in the handler
			// against the container it actually names, because the parent
			// arrives in the body rather than the URL.
			r.Route("/containers", func(r chi.Router) {
				r.With(require(karakuriauth.ActionContainerWrite, containerWrite)).Post("/", contH.Create)
				r.With(require(karakuriauth.ActionContainerRead, nil)).Get("/", contH.List)
				r.With(require(karakuriauth.ActionContainerRead, nil)).Get("/resources", contH.GetResourceContainers)
				r.With(require(karakuriauth.ActionContainerWrite, containerWrite)).Post("/resources", contH.SetResourceContainers)
				r.With(require(karakuriauth.ActionContainerRead, containerRes)).Get("/{id}", contH.Get)
				r.With(require(karakuriauth.ActionContainerWrite, containerRes)).Post("/{id}/name", contH.Rename)
				r.With(require(karakuriauth.ActionContainerMove, containerRes)).Post("/{id}/parent", contH.Reparent)
				r.With(require(karakuriauth.ActionContainerWrite, containerRes)).Delete("/{id}", contH.Delete)
			})

			r.Route("/domains", func(r chi.Router) {
				r.With(require(karakuriauth.ActionDomainRead, nil)).Get("/", domH.List)
				r.With(require(karakuriauth.ActionDomainRead, nil)).Get("/capabilities", domH.ListCapabilities)
				r.With(require(karakuriauth.ActionDomainRead, karakuriauth.DomainResource)).Get("/{id}/conformance", domH.Conformance)
			})

			// Digest schedules (Phase 21). Reading is a viewer permission —
			// somebody receiving a daily brief should be able to find out why
			// — while writing one is an operator's, because a schedule makes
			// Karakuri message a named address on a recurring basis.
			r.Route("/reports", func(r chi.Router) {
				r.With(require(karakuriauth.ActionReportRead, nil)).Get("/", repH.List)
				r.With(require(karakuriauth.ActionReportRead, nil)).Get("/preview", repH.Preview)
				r.With(require(karakuriauth.ActionReportWrite, nil)).Post("/", repH.Create)
				r.With(require(karakuriauth.ActionReportWrite, nil)).Delete("/{id}", repH.Delete)
				r.With(require(karakuriauth.ActionReportWrite, nil)).Post("/{id}/send", repH.Send)
			})

			r.With(require(karakuriauth.ActionResearchRun, nil)).Post("/research", resH.Run)

			// Authority-bounds audit log (Phase 13). Supports objective_id,
			// agent_id, kind, bounds_violation, since (RFC3339), and limit
			// query params. Auditor and admin only — a viewer can see the
			// system's work but not the record of who approved what.
			// The deployment-wide stream a dashboard follows. The route gate
			// answers "may you watch anything"; which events reach this
			// subscriber is decided per event, because the key names
			// everything and no URL-shaped check can narrow that.
			r.With(require(karakuriauth.StreamAction, twinList)).Get("/events", evtH.StreamAll)

			// The MCP endpoint (Phase 28). No route-level permission: the
			// subject of a call arrives inside a JSON-RPC body, so the gate is
			// per tool inside the handler, against the same actions and the
			// same scope sets every route above uses. Any authenticated
			// principal may speak the protocol; one holding nothing sees an
			// empty tool list.
			r.Post("/mcp", mcpH.ServeHTTP)

			r.With(require(karakuriauth.ActionAuditRead, nil)).Get("/audit", audH.List)
			r.With(require(karakuriauth.ActionAuditRead, nil)).Get("/audit/export", audH.ExportWindow)
			r.With(require(karakuriauth.ActionAuditRead, nil)).Get("/audit/{id}", audH.Get)
			// Filtered to the containers the caller may see, from the same
			// bindings the twin listing reads — a report must not be a way
			// around the tenancy those enforce.
			r.With(require(karakuriauth.ActionCostRead, costRead)).Get("/cost", quotaH.CostReport)
			r.With(require(karakuriauth.ActionCostRead, costRead)).Get("/cost/calls", callH.Sums)
			// Judge calibration (Phase 30). Admin only: it spends a model call
			// per resolved checkpoint and reads them across twins.
			r.With(require(karakuriauth.ActionEvalRun, nil)).Post("/eval/calibrate", evalH.Calibrate)
		})
	})

	// Mount the embedded React SPA at the root, AFTER /api/v1 has been
	// registered so REST + SSE win over the catch-all SPA fallback.
	r.Handle("/*", karakuriweb.Handler())

	return &App{Router: r, Loop: loopSvc, Memory: memSvc, Reconcile: reconcileSvc, Reports: reportSvc}
}

func (a *App) Handler() http.Handler { return a.Router }
