package software

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

// QuotaReader reads the quota windows of the coding agents the pack runs.
func (p *Pack) QuotaReader() providerquota.Reader {
	return packQuota{p}
}

// packQuota looks at the pack's registries on every read: the server takes the
// reader at boot, before any tenant's registry exists.
type packQuota struct{ pack *Pack }

// Windows merges the windows of the shared coding-agent instances, the latest
// observation of each name winning.
func (q packQuota) Windows(ctx context.Context) ([]providerquota.Window, error) {
	latest := map[string]providerquota.Window{}
	var failed error
	for _, reg := range q.pack.builtRegistries() {
		for _, inst := range reg.CLIAgents.List() {
			// An instance with tenants runs on each tenant's own credential, so
			// its windows are not the deployment's.
			if _, own := q.pack.cliOptions(reg, inst.Name)["tenants"].(map[string]any); own {
				continue
			}
			adapter, _ := reg.CLIAgents.Resolve(inst.Name)
			reader, ok := adapter.(providerquota.Reader)
			if !ok {
				continue
			}
			windows, err := reader.Windows(ctx)
			if err != nil {
				if !errors.Is(err, providerquota.ErrUnsupported) {
					failed = err
				}
				continue
			}
			for _, w := range windows {
				if seen, ok := latest[w.Name]; !ok || w.ObservedAt.After(seen.ObservedAt) {
					latest[w.Name] = w
				}
			}
		}
	}
	if len(latest) == 0 {
		if failed != nil {
			return nil, failed
		}
		return nil, providerquota.ErrUnsupported
	}
	return slices.SortedFunc(maps.Values(latest), func(a, b providerquota.Window) int {
		return strings.Compare(a.Name, b.Name)
	}), nil
}

// builtRegistries are the registries the pack's environments already use.
// Reading never builds one.
func (p *Pack) builtRegistries() []*tools.Registry {
	if p.secrets == nil {
		if p.tools == nil {
			return nil
		}
		return []*tools.Registry{p.tools}
	}
	p.secrets.mu.Lock()
	defer p.secrets.mu.Unlock()
	regs := make([]*tools.Registry, 0, len(p.secrets.cache))
	for _, t := range p.secrets.cache {
		regs = append(regs, t.reg)
	}
	return regs
}

// cliOptions are the configured options of a coding-agent instance. A tenant's
// registry holds them without the tenants map, so the configuration is asked.
func (p *Pack) cliOptions(reg *tools.Registry, instance string) map[string]any {
	if p.secrets != nil {
		return p.secrets.cfg.CLIAgents.Instances[instance].Options
	}
	return reg.CLIAgents.Options(instance)
}
