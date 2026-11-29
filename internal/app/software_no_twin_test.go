package app

import (
	"context"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6, wired as the server wires it: a call made for no twin
// carries no credential, because the issuer refuses an empty twin. The gateway
// still calls the software pack's server, so an observe tool and a verifier
// answer as they do for a twin; an acting tool is refused by the pack itself,
// and nothing acts.

// noTwinSetup is a gateway with a real issuer serving the software pack over a
// forge holding one pull request, a writingAgent and a repository's keeper.
type noTwinSetup struct {
	gw    *gateway.Gateway
	agent *writingAgent
	repo  string
}

func newNoTwinSetup(t *testing.T) noTwinSetup {
	t.Helper()
	repo := actingRepo(t)
	agent := &writingAgent{}
	reg := tools.NewRegistry()
	reg.CLIAgents.Set("agent", "stub", agent)
	reg.VC.Set("forge", "stub", &prForge{prs: []versioncontrol.PRSummary{{ID: "7", Number: 7, Title: "a pull request"}}})
	bindings := func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"cli_agents": "agent", "versioncontrol": "forge"}
	}
	gw := gateway.New(&rowStore{}, karakuriquota.Deps{}, &karakuriquota.Recorder{})
	server := credentialedServer(t, gw,
		software.NewWithTools(reg).MCPServer(bindings).WithWorkspaces(software.NewWorkspaces(repo, time.Hour, time.Now)))
	if err := gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the software pack: %v", err)
	}
	return noTwinSetup{gw: gw, agent: agent, repo: repo}
}

// worktreeCount is how many worktrees the repository has, its own included.
func worktreeCount(t *testing.T, repo string) int {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output() // #nosec G204 -- fixed binary, test path
	if err != nil {
		t.Fatalf("git worktree list: %v", err)
	}
	return strings.Count(string(out), "worktree ")
}

func TestReadsWithNoTwinAnswerAsWithATwin(t *testing.T) {
	s := newNoTwinSetup(t)
	// One bundle for both calls, so the two answers can be compared whole.
	bundle := bundleDir(t)
	reads := map[string]func() gateway.Call{
		"observe": fetchPRsCall,
		"verify": func() gateway.Call {
			call := fetchPRsCall()
			call.Capability = "software.verify.web_bundle_bytes"
			call.EnvID = "software.env.verify"
			call.Params = map[string]any{"workdir": bundle, "dir": "dist"}
			return call
		},
	}
	for name, build := range reads {
		t.Run(name, func(t *testing.T) {
			withTwin, err := s.gw.Call(context.Background(), build(), notOnTheInProcessPath(t))
			if err != nil || !withTwin.Success {
				t.Fatalf("%s with a twin: err %v, result %+v", name, err, withTwin)
			}
			call := build()
			call.TwinID = ""
			noTwin, err := s.gw.Call(context.Background(), call, notOnTheInProcessPath(t))
			if err != nil {
				t.Fatalf("%s with no twin failed: %v", name, err)
			}
			if !reflect.DeepEqual(noTwin, withTwin) {
				t.Errorf("%s with no twin answered %+v, want what it answers with a twin, %+v", name, noTwin, withTwin)
			}
		})
	}
}

func TestAnActingCallWithNoTwinIsRefusedByThePackAndNothingActs(t *testing.T) {
	s := newNoTwinSetup(t)
	before := worktreeCount(t, s.repo)
	call := writeCodeCall()
	call.TwinID = ""

	got, err := s.gw.Call(context.Background(), call, notOnTheInProcessPath(t))
	if err == nil {
		t.Errorf("write_code with no twin was not refused: %+v", got)
	}
	if got.Success {
		t.Errorf("write_code with no twin succeeded: %+v", got)
	}
	if n := len(s.agent.worktrees()); n != 0 {
		t.Errorf("the coding agent ran %d times for a call with no twin, want none", n)
	}
	if after := worktreeCount(t, s.repo); after != before {
		t.Errorf("the repository has %d worktrees after the refused call, want %d: the pack made one", after, before)
	}
}
