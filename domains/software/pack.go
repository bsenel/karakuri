// Package software implements the Karakuri Software Development domain pack.
package software

import (
	"context"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/version"
)

type Pack struct {
	tools *tools.Registry
	// issuer mints the credential a delegation holds for Karakuri's own MCP
	// tools; nil until AttachDelegationIssuer.
	issuer delegationIssuer
	// ownAuthors says whose pull request comments are the deployment's own.
	ownAuthors config.OwnAuthorsConfig
	// reviewRoundLimit is the declared review round limit; 0 means none.
	reviewRoundLimit int
	// store is the audit log the record of Karakuri's own comments is read
	// from (Phase 40 step 12a); nil until WithStorage.
	store storage.StorageAdapter
	// secrets resolves each tenant's adapters from the tools configuration
	// (Phase 39 step 5); nil until WithToolsConfig, when every tenant shares
	// tools.
	secrets *tenantResolver
	// redact takes every configured secret out of what the pack hands back
	// (Phase 39 step 5, slice S3); nil until WithToolsConfig.
	redact *redactor
}

// WithToolsConfig gives the pack the tools configuration it resolves each
// tenant's secrets from (Phase 39 step 5). It takes the place of a registry
// handed to NewWithTools.
func (p *Pack) WithToolsConfig(cfg config.ToolsConfig) *Pack {
	p.secrets = newTenantResolver(cfg)
	p.redact = newRedactor(cfg)
	return p
}

// toolsFor is the tools of the tenant ctx is built for: its own when the pack
// resolves secrets per tenant, the shared registry otherwise.
func (p *Pack) toolsFor(ctx environment.BuildContext) tenantTools {
	if p.secrets != nil {
		return p.secrets.forTenant(ctx.TenantID)
	}
	return tenantTools{reg: p.tools}
}

// WithStorage gives the git environment the audit log it reads the comments
// Karakuri posted from (Phase 40 step 12a).
func (p *Pack) WithStorage(s storage.StorageAdapter) *Pack {
	p.store = s
	return p
}

// WithReviewRoundLimit sets how many answered third-party comment rounds a
// stream pull request takes before the stream waits for the owner (Phase 40
// step 12).
func (p *Pack) WithReviewRoundLimit(n int) *Pack {
	p.reviewRoundLimit = n
	return p
}

// WithOwnAuthors sets the accounts whose pull request comments are the
// deployment's own (Phase 40 step 12a).
func (p *Pack) WithOwnAuthors(a config.OwnAuthorsConfig) *Pack {
	p.ownAuthors = a
	return p
}

// AttachDelegationIssuer gives the CLI environment the issuer for delegation
// credentials. It is separate from the constructor because the pack is built
// before the auth stack the issuer signs with; environments built afterwards
// see it.
func (p *Pack) AttachDelegationIssuer(issuer delegationIssuer) { p.issuer = issuer }

// New constructs a software domain pack without tool adapters — environments
// fall back to no-op behavior. Used by tests and the conformance suite.
func New() *Pack { return &Pack{} }

// NewWithTools constructs a software pack whose environments dispatch to the
// supplied tool registry (real GitHub / Linear / Slack adapters when configured).
func NewWithTools(reg *tools.Registry) *Pack { return &Pack{tools: reg} }

func (p *Pack) ID() string      { return "software" }
func (p *Pack) Name() string    { return "Software Development" }
func (p *Pack) Version() string { return "1.0.0" }
func (p *Pack) Description() string {
	return "Capabilities, environments, and agents for autonomous software development"
}

func (p *Pack) Init(_ context.Context, _ domain.Config) error { return nil }

func (p *Pack) Teardown(_ context.Context) error { return nil }

func (p *Pack) Capabilities() []capability.Capability {
	return append(softwareCapabilities(), selfImproveCapabilities()...)
}

func (p *Pack) EnvironmentFactories() []environment.Factory {
	factories := softwareEnvironmentFactories(p.toolsFor, p.ownAuthors, p.reviewRoundLimit)
	for i, f := range factories {
		if f.EnvID == EnvGit && p.store != nil {
			build := f.Build
			factories[i].Build = func(ctx environment.BuildContext) (environment.Environment, error) {
				env, err := build(ctx)
				if git, ok := env.(*gitEnv); ok {
					git.posted = newPostedCommentReader(p.store)
				}
				return env, err
			}
			continue
		}
		if f.EnvID == deliveryWorkEnvID && p.store != nil {
			build := f.Build
			factories[i].Build = func(ctx environment.BuildContext) (environment.Environment, error) {
				env, err := build(ctx)
				if work, ok := env.(*deliveryWorkEnv); ok {
					work.posted = newPostedCommentReader(p.store)
				}
				return env, err
			}
			continue
		}
		if f.EnvID == "software.env.discovery_trigger" && p.store != nil {
			build := f.Build
			factories[i].Build = func(ctx environment.BuildContext) (environment.Environment, error) {
				env, err := build(ctx)
				if trigger, ok := env.(*discoveryTriggerEnv); ok {
					trigger.src.Posted = newPostedCommentReader(p.store)
					trigger.src.ClosingComment = newClosingComment(trigger.vc, p.ownAuthors, trigger.src.Posted)
					trigger.src.LastCycleEnd = newLastCycleEnd(p.store, marketDiscoveryTemplateID)
				}
				return env, err
			}
			continue
		}
		if f.EnvID != "software.env.cli_agent" {
			continue
		}
		build := f.Build
		factories[i].Build = func(ctx environment.BuildContext) (environment.Environment, error) {
			env, err := build(ctx)
			if cli, ok := env.(*cliEnv); ok {
				cli.issuer = p.issuer
			}
			return env, err
		}
	}
	// The redactor wraps last, outside every assertion above, so it is the
	// outermost wrapper of each environment.
	return redactFactories(append(factories, platformTelemetryFactory(), p.handedBlockersFactory()), p.redact)
}

// handedBlockersFactory builds the environment the engineering_backlog stream
// reads the handed-over blockers from (Phase 40 step 14c), bound to the
// store's reconcile states of the twin it is built for, and to the twin's
// forge, where the backlog stream's pull requests say which kinds are filed.
// Without a store it is blind: an error, never "nothing handed over".
//
// Only the backlog stream's objective is given the audit reads: a row may make
// the observation third party, which sends every plan with actions to a person,
// and no other stream files the entry the rows are evidence for (EB-020).
func (p *Pack) handedBlockersFactory() environment.Factory {
	return environment.Factory{
		EnvID:       EnvHandedBlockers,
		Domain:      "software",
		Description: "The blockers the streams handed to the engineering backlog, one per kind, with their evidence",
		Build: func(ctx environment.BuildContext) (environment.Environment, error) {
			vc, err := boundVC(p.toolsFor(ctx), ctx)
			if err != nil {
				return &blindTenantEnv{id: EnvHandedBlockers, err: err}, nil
			}
			if p.store == nil {
				return NewHandedBlockersEnvironment(EnvHandedBlockers, nil, vc, version.Revision()), nil
			}
			env := &handedBlockersEnv{
				id: EnvHandedBlockers, read: readTwinHandovers(p.store, ctx.TwinID), vc: vc,
				builtFrom: version.Revision(), redact: p.redact,
			}
			if ctx.TemplateID == engineeringBacklogTemplateID {
				env.listEvents, env.getEvent = p.store.ListToolEvents, p.store.GetToolEvent
			}
			return env, nil
		},
	}
}

func (p *Pack) AgentDefinitions() []agent.Definition {
	return append(append(softwareAgentDefinitions(), selfImproveAgents()...), pullRequestReviewAgent())
}

func (p *Pack) ObjectiveTemplates() []objective.Template {
	return append(append(append(softwareObjectiveTemplates(), selfImproveTemplates()...), streamTemplates()...), pullRequestReviewTemplate())
}

func (p *Pack) PlannerHints() []domain.PlannerHint {
	return softwarePlannerHints()
}
