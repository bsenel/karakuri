package software

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

// QuotaReader reads the quota windows of the coding agents the pack runs. It
// reads the adapters of the registries the pack has built by the time it is
// asked, and builds none.
func (p *Pack) QuotaReader() providerquota.Reader { return packQuota{p} }

type packQuota struct{ pack *Pack }

// Windows is the latest observation of each window name, sorted by name. An
// instance with a tenants map is left out: its quota is a tenant's own.
func (q packQuota) Windows(ctx context.Context) ([]providerquota.Window, error) {
	latest := map[string]providerquota.Window{}
	read := func(reg *tools.Registry, perTenant func(instance string) bool) error {
		if reg == nil {
			return nil
		}
		for _, info := range reg.CLIAgents.List() {
			name := info.Name
			if perTenant(name) {
				continue
			}
			adapter, _ := reg.CLIAgents.Resolve(name)
			reader, ok := adapter.(providerquota.Reader)
			if !ok {
				continue
			}
			windows, err := reader.Windows(ctx)
			if err != nil && !errors.Is(err, providerquota.ErrUnsupported) {
				return err
			}
			for _, w := range windows {
				if seen, ok := latest[w.Name]; !ok || w.ObservedAt.After(seen.ObservedAt) {
					latest[w.Name] = w
				}
			}
		}
		return nil
	}

	if r := q.pack.secrets; r != nil {
		perTenant := func(instance string) bool {
			_, ok := r.cfg.CLIAgents.Instances[instance].Options["tenants"].(map[string]any)
			return ok
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, t := range r.cache {
			if err := read(t.reg, perTenant); err != nil {
				return nil, err
			}
		}
	} else if err := read(q.pack.tools, func(string) bool { return false }); err != nil {
		return nil, err
	}

	if len(latest) == 0 {
		return nil, providerquota.ErrUnsupported
	}
	windows := make([]providerquota.Window, 0, len(latest))
	for _, w := range latest {
		windows = append(windows, w)
	}
	slices.SortFunc(windows, func(a, b providerquota.Window) int { return strings.Compare(a.Name, b.Name) })
	return windows, nil
}
