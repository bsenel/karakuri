package app

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/messaging"
	"github.com/bsenel/karakuri/internal/platform/tools/projectmgmt"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6, slice S4, provenance through the gateway (AGENTS.md rule
// 9). The gateway marks a result that states no trust as third party, and
// environment.TrustOperator is that same zero value, so a result of the
// software pack's server holding only what the pack or the plan wrote must
// say so in a way that survives the gateway, or every later plan of the pass
// escalates. In process these tools state nothing and do not escalate.
//
// Only the operator side is pinned here: a third-party result passes through
// the gateway whatever the pack said, so those are pinned at the pack's server
// in domains/software/pack_served_test.go.

// ticketTracker is a bound project management instance that files every
// ticket as TICK-1.
type ticketTracker struct{ *projectmgmt.NoOp }

func (ticketTracker) Name() string { return "tracker" }
func (ticketTracker) Active() bool { return true }
func (ticketTracker) CreateTicket(context.Context, projectmgmt.Ticket) (string, error) {
	return "TICK-1", nil
}

// teamChat is a bound messaging instance that accepts every message.
type teamChat struct{ *messaging.NoOp }

func (teamChat) Name() string                                      { return "chat" }
func (teamChat) Active() bool                                      { return true }
func (teamChat) PostMessage(context.Context, string, string) error { return nil }

// ownReadyBranch is the branch of a pull request the deployment's own author
// opened and already marked ready, so mark_ready reads it and writes nothing.
const ownReadyBranch = "karakuri/phase-39-step-06-served"

// operatorGateway is a gateway serving the software pack over a forge holding
// that pull request, a tracker and a chat, wired with both sides of the call
// credential.
func operatorGateway(t *testing.T) *gateway.Gateway {
	t.Helper()
	reg := tools.NewRegistry()
	reg.VC.Set("forge", "stub", &prForge{NoOp: versioncontrol.NewNoOp(), prs: []versioncontrol.PRSummary{{
		ID: "7", Number: 7, Title: "feat(software): serve every acting tool", HeadBranch: ownReadyBranch,
		HeadSHA: "c1", BaseBranch: "main", OwnAuthor: true, UpdatedAt: time.Now(),
	}}})
	reg.ProjectMgmt.Set("tracker", "stub", ticketTracker{projectmgmt.NewNoOp()})
	reg.Messaging.Set("chat", "stub", teamChat{messaging.NewNoOp()})
	bindings := func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"versioncontrol": "forge", "projectmgmt": "tracker", "messaging": "chat"}
	}
	gw := gateway.New(&rowStore{}, karakuriquota.Deps{}, &karakuriquota.Recorder{})
	server := credentialedServer(t, gw, software.NewWithTools(reg).MCPServer(bindings))
	if err := gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the software pack: %v", err)
	}
	return gw
}

func TestAResultHoldingOnlyThePacksOrThePlansTextComesBackThroughTheGatewayAsTheOperators(t *testing.T) {
	cases := []struct {
		name, tool, env string
		params          map[string]any
	}{
		// The tracker's ticket ID and the adapter's name; the title is the plan's.
		{"create_ticket", "software.act.create_ticket", "software.env.ticket", map[string]any{"title": "follow up", "body": "the plan's text"}},
		// The adapter's name and the channel the plan named.
		{"send_message", "software.act.send_message", "software.env.communication", map[string]any{"channel": "#delivery", "text": "group 1 is ready"}},
		// The plan's own draft, recorded back.
		{"write_design_doc", "software.act.write_design_doc", string(software.EnvGit), map[string]any{"design": "one page on the gateway"}},
		// A pull request the deployment's own author opened: its number, URL
		// and head, none of a stranger's writing.
		{"mark_ready on the deployment's own pull request", "software.act.mark_ready", string(software.EnvGit), map[string]any{"branch": ownReadyBranch}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := fetchPRsCall()
			call.Capability, call.EnvID, call.Params = tc.tool, tc.env, tc.params

			got, err := operatorGateway(t).Call(context.Background(), call, notOnTheInProcessPath(t))
			if err != nil {
				t.Fatalf("%s through the gateway: %v", tc.tool, err)
			}
			if !got.Success {
				t.Fatalf("%s through the gateway failed: %s", tc.tool, got.Error)
			}
			if got.Trust.IsThirdParty() {
				t.Errorf("trust = %q; %s holds only what the pack or the plan wrote, and must not escalate the pass's later plans", got.Trust, tc.tool)
			}
		})
	}
}
