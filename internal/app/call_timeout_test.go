package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/tools"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6, slice S3: gateway.call_timeout_seconds from the
// configuration is the timeout the gateway wired by withCallCredentials, as
// BootstrapServer wires it, enforces on a pack call. Two values, so a gateway
// that enforces a timeout of its own rather than the configured one fails one
// of them.

const slowTool capability.CapabilityID = "test.act.slow"

// stubCapApp releases the stub when the gateway never times it out, so a red
// test fails instead of hanging on the hour-long default.
const stubCapApp = 6 * time.Second

// ignoringPack is a pack's server whose one tool ignores its context and holds
// until released.
type ignoringPack struct {
	release chan struct{}
	once    sync.Once
	done    chan struct{}
}

func newIgnoringPack() *ignoringPack {
	p := &ignoringPack{release: make(chan struct{}), done: make(chan struct{})}
	time.AfterFunc(stubCapApp, p.free)
	return p
}

func (p *ignoringPack) free() { p.once.Do(func() { close(p.release) }) }

func (p *ignoringPack) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{slowTool}, nil
}

func (p *ignoringPack) CallTool(_ context.Context, _ domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		return environment.ActionResult{Success: true}, nil
	}
	defer close(p.done)
	<-p.release
	return environment.ActionResult{Success: true}, nil
}

func loadGatewayConfig(t *testing.T, seconds int) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := fmt.Sprintf("gateway:\n  call_timeout_seconds: %d\n", seconds)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestTheConfiguredCallTimeoutIsTheOneTheWiredGatewayEnforces(t *testing.T) {
	for _, seconds := range []int{2, 3} {
		t.Run(fmt.Sprintf("%ds", seconds), func(t *testing.T) {
			cfg := loadGatewayConfig(t, seconds)
			want := time.Duration(seconds) * time.Second
			if got := cfg.Gateway.CallTimeout(); got != want {
				t.Fatalf("the configuration reads a call timeout of %s, want %s", got, want)
			}

			gw := gateway.New(&rowStore{}, karakuriquota.Deps{}, &karakuriquota.Recorder{})
			bindings := func(context.Context, domain.CallContract) map[string]string { return nil }
			_ = withCallCredentials(gw, software.NewWithTools(tools.NewRegistry()).MCPServer(bindings), callIssuer(t), cfg.Gateway.CallTimeout())
			pack := newIgnoringPack()
			if err := gw.ServePack(context.Background(), "slow", pack); err != nil {
				t.Fatalf("serve the pack: %v", err)
			}
			defer func() {
				pack.free()
				<-pack.done
			}()

			call := fetchPRsCall()
			call.Capability = string(slowTool)
			start := time.Now()
			result, err := gw.Call(context.Background(), call, notOnTheInProcessPath(t))
			elapsed := time.Since(start)

			const slack = 300 * time.Millisecond
			if elapsed < want-slack || elapsed > want+slack {
				t.Errorf("the call returned after %s, want at the configured %s", elapsed, want)
			}
			if result.Success || err == nil {
				t.Errorf("result = %+v, err = %v; a call that outlived the configured timeout must fail", result, err)
			}
			if err != nil && !strings.Contains(err.Error(), want.String()) {
				t.Errorf("err = %q, want it to name the configured timeout %s", err, want)
			}
		})
	}
}
