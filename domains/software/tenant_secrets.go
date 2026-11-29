package software

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

// credentialOptions are the instance options that hold a secret. A tenant
// never inherits one of them from its instance (Phase 39 step 5, rule b).
var credentialOptions = []string{"token", "api_key", "app_key", "bot_token", "bearer_token", "oauth_token", "password"}

// tenantTools is what one tenant's calls resolve their adapters from: a
// registry holding the instances the tenant has a secret for, and, for every
// other instance of a slot the pack uses, the error that says why the tenant
// cannot see through it.
type tenantTools struct {
	reg *tools.Registry
	// defaults is each slot's default instance name, for a binding that names
	// none.
	defaults map[string]string
	// blind maps slot, then instance, to the cannot-see error.
	blind map[string]map[string]error
}

// blindFor is the cannot-see error of the instance binding names in slot, or
// the slot's default when binding is empty; nil when the tenant can see
// through it, or when no such instance is configured.
func (t tenantTools) blindFor(slot, binding string) error {
	if binding == "" {
		binding = t.defaults[slot]
	}
	return t.blind[slot][binding]
}

// tenantResolver builds, from the tools configuration, the registry each
// tenant's calls use, once per tenant.
type tenantResolver struct {
	cfg   config.ToolsConfig
	mu    sync.Mutex
	cache map[string]tenantTools
}

func newTenantResolver(cfg config.ToolsConfig) *tenantResolver {
	return &tenantResolver{cfg: cfg, cache: map[string]tenantTools{}}
}

// forTenant is the tenant's tools, built on first use and cached. It holds
// the lock while building so two concurrent first calls build one registry.
func (r *tenantResolver) forTenant(tenant string) tenantTools {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.cache[tenant]; ok {
		return t
	}
	t := r.build(tenant)
	r.cache[tenant] = t
	return t
}

// build resolves only the slots the pack uses. MCP is left out on purpose:
// its servers belong to the orchestrator, and building the slot would start
// them. Research needs no configuration and comes with every registry.
func (r *tenantResolver) build(tenant string) tenantTools {
	var pruned config.ToolsConfig
	t := tenantTools{defaults: map[string]string{}, blind: map[string]map[string]error{}}
	for _, s := range []struct {
		name string
		src  config.SlotConfig
		dst  *config.SlotConfig
	}{
		{"versioncontrol", r.cfg.VersionControl, &pruned.VersionControl},
		{"projectmgmt", r.cfg.ProjectMgmt, &pruned.ProjectMgmt},
		{"messaging", r.cfg.Messaging, &pruned.Messaging},
		{"cli_agents", r.cfg.CLIAgents, &pruned.CLIAgents},
		{"observability", r.cfg.Observability, &pruned.Observability},
	} {
		s.dst.Default = s.src.Default
		s.dst.Instances = map[string]config.InstanceConfig{}
		t.defaults[s.name] = s.src.Default
		for name, inst := range s.src.Instances {
			opts, err := tenantOptions(s.name, name, inst, tenant)
			if err != nil {
				if t.blind[s.name] == nil {
					t.blind[s.name] = map[string]error{}
				}
				t.blind[s.name][name] = err
				continue
			}
			s.dst.Instances[name] = config.InstanceConfig{Type: inst.Type, Options: opts}
		}
	}
	t.reg = tools.NewRegistryFromConfig(pruned)
	return t
}

// tenantOptions are the options instance serves tenant's calls with:
//
//	(a) an instance with no tenants: its own options, for every tenant;
//	(b) a tenant in the map: the instance's options with the tenant's over
//	    them, without any credential option of the instance;
//	(c) a tenant not in the map, or whose entry holds no secret: an error;
//	(d) an empty tenant: the instance's own options if they hold a secret,
//	    otherwise an error.
//
// The error names the slot, the instance and the tenant, never a secret.
func tenantOptions(slot, instance string, inst config.InstanceConfig, tenant string) (map[string]any, error) {
	tenants, ok := inst.Options["tenants"].(map[string]any)
	if !ok {
		return inst.Options, nil
	}
	own := make(map[string]any, len(inst.Options))
	for k, v := range inst.Options {
		if k != "tenants" {
			own[k] = v
		}
	}
	if tenant == "" {
		if hasSecret(own) {
			return own, nil
		}
		return nil, fmt.Errorf("software: %s instance %q has no secret of its own for a call that names no tenant: cannot see", slot, instance)
	}
	entry, ok := tenants[tenant].(map[string]any)
	if !ok || !hasSecret(entry) {
		return nil, fmt.Errorf("software: %s instance %q has no secret for tenant %q: cannot see", slot, instance, tenant)
	}
	for _, k := range credentialOptions {
		delete(own, k)
		delete(own, k+"_env")
	}
	for k, v := range entry {
		own[k] = v
	}
	return own, nil
}

// hasSecret reports whether opts hold a non-empty credential option.
func hasSecret(opts map[string]any) bool {
	for _, k := range credentialOptions {
		if s, ok := opts[k].(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

// blindTenantEnv is the environment a factory builds for a tenant that has no
// secret for the instance it needs: it reports the error on every read and
// act, and a snapshot with an empty SHA (AGENTS.md rule 10). It is built
// rather than failing the build, because the loop leaves out an environment
// whose build fails and would then not know it is blind.
type blindTenantEnv struct {
	id  environment.EnvironmentID
	err error
}

func (e *blindTenantEnv) ID() environment.EnvironmentID { return e.id }
func (e *blindTenantEnv) Domain() string                { return "software" }

func (e *blindTenantEnv) Observe(context.Context, environment.ObservationQuery) (environment.Observation, error) {
	return environment.Observation{}, e.err
}

func (e *blindTenantEnv) Act(context.Context, environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{Success: false, Error: e.err.Error()}, e.err
}

func (e *blindTenantEnv) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	return nil, e.err
}

func (e *blindTenantEnv) Snapshot(context.Context) (environment.EnvironmentSnapshot, error) {
	return environment.EnvironmentSnapshot{EnvID: e.id}, e.err
}
