package software

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
)

// Phase 53 step 2: the pack's quota reader is read from the adapters its own
// environments run the coding agent through.

// quotaCLI is a claude binary that prints whatever report last wrote.
type quotaCLI struct{ bin, out string }

func newQuotaCLI(t *testing.T) quotaCLI {
	t.Helper()
	dir := t.TempDir()
	c := quotaCLI{bin: filepath.Join(dir, "claude"), out: filepath.Join(dir, "stream")}
	if err := os.WriteFile(c.bin, fmt.Appendf(nil, "#!/bin/sh\ncat %q\n", c.out), 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

// report makes the next run report window name at share.
func (c quotaCLI) report(t *testing.T, name string, share float64) {
	t.Helper()
	line := fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":%q,"utilization":%v,"resetsAt":%d}}`+"\n",
		name, share, time.Now().Add(time.Hour).Unix())
	if err := os.WriteFile(c.out, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
}

// quotaWorktree is a repository that is its own origin: the environment reads
// origin's refs after a run.
func quotaWorktree(t *testing.T) string {
	t.Helper()
	root := packRepo(t)
	cmd := exec.Command("git", "remote", "add", "origin", root) // #nosec G204 -- fixed binary, test arguments
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git remote add: %v: %s", err, out)
	}
	return root
}

// delegate runs one delegation through the cli_agent environment the pack
// builds for tenant.
func delegate(t *testing.T, pack *Pack, tenant, instance string) {
	t.Helper()
	env, err := factoryOf(t, pack, "software.env.cli_agent").Build(environment.BuildContext{
		TwinID: "twin-1", TenantID: tenant, AdapterBindings: map[string]string{"cli_agents": instance}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	res, err := env.Act(context.Background(), environment.Action{
		CapabilityID: "software.act.write_code",
		Params:       map[string]any{"prompt": "p", "allowed_tools": []any{"Read"}, "worktree_path": quotaWorktree(t)},
	})
	if msg := failureText(res, err); msg != "" {
		t.Fatalf("write_code failed: %s", msg)
	}
}

func cliAgents(instances map[string]config.InstanceConfig) config.ToolsConfig {
	return config.ToolsConfig{CLIAgents: config.SlotConfig{Default: "agent", Instances: instances}}
}

func claudeInstance(bin string) config.InstanceConfig {
	return config.InstanceConfig{Type: "claude_code", Options: map[string]any{"binary": bin}}
}

// wantShares checks the used share of every window the reader gives, and that
// no window is listed twice.
func wantShares(t *testing.T, r providerquota.Reader, want map[string]float64) {
	t.Helper()
	windows, err := r.Windows(context.Background())
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	got := map[string]float64{}
	for _, w := range windows {
		if _, twice := got[w.Name]; twice {
			t.Errorf("window %q is listed twice", w.Name)
		}
		if w.UsedShare == nil {
			t.Fatalf("window %q has no used share", w.Name)
		}
		got[w.Name] = *w.UsedShare
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("shares = %v, want %v", got, want)
	}
}

func wantUnsupported(t *testing.T, r providerquota.Reader) {
	t.Helper()
	windows, err := r.Windows(context.Background())
	if !errors.Is(err, providerquota.ErrUnsupported) || len(windows) != 0 {
		t.Errorf("Windows = %+v, %v; want none and ErrUnsupported", windows, err)
	}
}

func TestQuotaReaderWithNothingSeenIsUnsupportedAndBuildsNoRegistry(t *testing.T) {
	cli := newQuotaCLI(t)
	pack := tenantPack(cliAgents(map[string]config.InstanceConfig{"agent": claudeInstance(cli.bin)}))

	wantUnsupported(t, pack.QuotaReader())
	if n := len(pack.secrets.cache); n != 0 {
		t.Errorf("reading the quota built %d registries, want none", n)
	}

	wantUnsupported(t, New().QuotaReader())
}

// The server takes the reader at boot, before any registry exists.
func TestQuotaReaderSeesARunOfTheEnvironmentThePackBuilds(t *testing.T) {
	cli := newQuotaCLI(t)
	pack := tenantPack(cliAgents(map[string]config.InstanceConfig{"agent": claudeInstance(cli.bin)}))
	reader := pack.QuotaReader()

	cli.report(t, "five_hour", 0.25)
	delegate(t, pack, "acme", "agent")

	wantShares(t, reader, map[string]float64{"five_hour": 0.25})
}

func TestQuotaReaderKeepsTheLatestObservationOfEachWindow(t *testing.T) {
	cli := newQuotaCLI(t)
	pack := tenantPack(cliAgents(map[string]config.InstanceConfig{"agent": claudeInstance(cli.bin)}))
	reader := pack.QuotaReader()

	cli.report(t, "seven_day", 0.5)
	delegate(t, pack, "acme", "agent")
	cli.report(t, "five_hour", 0.2)
	delegate(t, pack, "acme", "agent")
	cli.report(t, "five_hour", 0.7)
	delegate(t, pack, "globex", "agent")

	// Read more than once: the registries are walked in map order.
	for range 20 {
		wantShares(t, reader, map[string]float64{"five_hour": 0.7, "seven_day": 0.5})
	}

	cli.report(t, "five_hour", 0.4)
	delegate(t, pack, "acme", "agent")
	for range 20 {
		wantShares(t, reader, map[string]float64{"five_hour": 0.4, "seven_day": 0.5})
	}
}

// An instance with a tenants map runs on each tenant's own credential, so its
// windows are not the deployment's.
func TestQuotaReaderLeavesOutATenantsOwnWindows(t *testing.T) {
	shared, own := newQuotaCLI(t), newQuotaCLI(t)
	perTenant := claudeInstance(own.bin)
	perTenant.Options["tenants"] = map[string]any{"acme": map[string]any{"oauth_token": "acme-own"}}
	pack := tenantPack(cliAgents(map[string]config.InstanceConfig{
		"agent": claudeInstance(shared.bin), "own": perTenant}))
	reader := pack.QuotaReader()

	own.report(t, "five_hour", 0.9)
	delegate(t, pack, "acme", "own")
	wantUnsupported(t, reader)

	shared.report(t, "seven_day", 0.1)
	delegate(t, pack, "acme", "agent")
	wantShares(t, reader, map[string]float64{"seven_day": 0.1})
}

func TestQuotaReaderWithoutAToolsConfigurationReadsTheSharedRegistry(t *testing.T) {
	cli := newQuotaCLI(t)
	reg := tools.NewRegistry()
	reg.CLIAgents.Set("agent", "claude_code", cliagent.NewClaudeCode(cli.bin))
	reg.CLIAgents.Set("noop", "noop", cliagent.NewNoOp())
	pack := NewWithTools(reg)
	reader := pack.QuotaReader()
	wantUnsupported(t, reader)

	cli.report(t, "five_hour", 0.6)
	delegate(t, pack, "", "agent")

	wantShares(t, reader, map[string]float64{"five_hour": 0.6})
}
