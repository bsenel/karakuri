package software

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
)

const (
	testMCPURL   = "https://karakuri.example/api/v1/mcp"
	testMCPToken = "tok-delegation-secret-1"
)

// recordingCLI is a wired coding-agent adapter that keeps what it was handed.
type recordingCLI struct {
	calls []cliagent.DelegateInput
	err   error
	// name stands in for a real adapter's name, which decides whether an empty
	// tool list is refused; empty is "recording".
	name string
}

func (c *recordingCLI) Name() string {
	if c.name != "" {
		return c.name
	}
	return "recording"
}
func (*recordingCLI) Active() bool { return true }
func (c *recordingCLI) Delegate(_ context.Context, in cliagent.DelegateInput) (cliagent.DelegateOutput, error) {
	// The push-log hook's directory is fresh for every run, so it is recorded
	// by what it is, letting two runs' inputs be compared whole.
	if len(in.Env) > 0 {
		env := maps.Clone(in.Env)
		for k, v := range env {
			if v == "core.hooksPath" && strings.HasPrefix(k, "GIT_CONFIG_KEY_") {
				env["GIT_CONFIG_VALUE_"+strings.TrimPrefix(k, "GIT_CONFIG_KEY_")] = "<push log dir>"
			}
		}
		in.Env = env
	}
	c.calls = append(c.calls, in)
	if c.err != nil {
		return cliagent.DelegateOutput{}, c.err
	}
	return cliagent.DelegateOutput{Summary: "did " + in.Prompt}, nil
}
func (*recordingCLI) Stream(context.Context, cliagent.DelegateInput) (<-chan cliagent.DelegateChunk, error) {
	ch := make(chan cliagent.DelegateChunk)
	close(ch)
	return ch, nil
}

// recordingIssuer hands out one fixed credential and keeps every call.
type recordingIssuer struct {
	twins    []string
	timeouts []time.Duration
	revoked  []DelegationCredential
	expires  time.Time
}

func (i *recordingIssuer) Issue(_ context.Context, twinID string, timeout time.Duration) (DelegationCredential, error) {
	i.twins = append(i.twins, twinID)
	i.timeouts = append(i.timeouts, timeout)
	return DelegationCredential{
		Token: testMCPToken, PrincipalID: "principal-1", TwinID: twinID, ExpiresAt: i.expires,
	}, nil
}

func (i *recordingIssuer) Revoke(_ context.Context, c DelegationCredential) error {
	i.revoked = append(i.revoked, c)
	return nil
}

func newRecordingIssuer() *recordingIssuer {
	return &recordingIssuer{expires: time.Date(2026, 10, 10, 12, 10, 0, 0, time.UTC)}
}

// delegateAction is a delegation that asks for the given Karakuri tools; with
// none, params carries no karakuri_tools at all. Its worktree is a real one
// with an origin, because Act reads origin's refs around the run and refuses
// when it cannot (Phase 40 step 3).
func delegateAction(t *testing.T, karakuriTools ...string) environment.Action {
	t.Helper()
	params := map[string]any{"prompt": "read the audit log", "worktree_path": newSalvageFixture(t).worktree}
	if len(karakuriTools) > 0 {
		list := make([]any, 0, len(karakuriTools))
		for _, n := range karakuriTools {
			list = append(list, n)
		}
		params["karakuri_tools"] = list
	}
	return environment.Action{CapabilityID: "software.act.delegate_to_cli", Params: params}
}

func attachingEnv(cli cliagent.CLIAgentAdapter, iss delegationIssuer) *cliEnv {
	return &cliEnv{id: "software.env.cli_agent", cli: cli, twinID: "twin-1",
		attachMCP: true, mcpURL: testMCPURL, issuer: iss}
}

// Asking for Karakuri tools on an instance that does not attach them is a
// failure, not a delegation without them: the run would go ahead, bill, and
// report on a question it could not look up.
func TestKarakuriToolsRefusedWhenAttachmentIsOff(t *testing.T) {
	cli, iss := &recordingCLI{}, newRecordingIssuer()
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, twinID: "twin-1", issuer: iss}

	res, err := env.Act(context.Background(), delegateAction(t, "audit_list"))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if res.Success {
		t.Error("delegated without the Karakuri tools the action asked for")
	}
	if !strings.Contains(res.Error, "karakuri_tools") || !strings.Contains(res.Error, "attach_karakuri_mcp") {
		t.Errorf("refusal does not name what was asked for and the option that is off: %q", res.Error)
	}
	if len(cli.calls) != 0 {
		t.Errorf("adapter was called %d times", len(cli.calls))
	}
	if len(iss.twins) != 0 {
		t.Error("a credential was issued for a delegation that did not run")
	}
}

// An action that asks for no Karakuri tools is delegated exactly as it is
// today, attachment enabled or not, and nothing is issued for it.
func TestNoKarakuriToolsMeansNoAttachment(t *testing.T) {
	base := &recordingCLI{}
	baseline := delegateAction(t)
	if _, err := (&cliEnv{id: "software.env.cli_agent", cli: base}).Act(context.Background(), baseline); err != nil {
		t.Fatalf("act: %v", err)
	}
	if len(base.calls) != 1 {
		t.Fatalf("baseline adapter calls = %d, want 1", len(base.calls))
	}

	// The same worktree as the baseline, so the inputs can be compared whole.
	absent := environment.Action{CapabilityID: baseline.CapabilityID, Params: maps.Clone(baseline.Params)}
	empty := environment.Action{CapabilityID: baseline.CapabilityID, Params: maps.Clone(baseline.Params)}
	empty.Params["karakuri_tools"] = []any{}

	for name, a := range map[string]environment.Action{
		"absent":     absent,
		"empty list": empty,
	} {
		t.Run(name, func(t *testing.T) {
			cli, iss := &recordingCLI{}, newRecordingIssuer()
			res, err := attachingEnv(cli, iss).Act(context.Background(), a)
			if err != nil {
				t.Fatalf("act: %v", err)
			}
			if !res.Success {
				t.Fatalf("delegation failed: %s", res.Error)
			}
			if len(cli.calls) != 1 {
				t.Fatalf("adapter calls = %d, want 1", len(cli.calls))
			}
			if cli.calls[0].MCP != nil {
				t.Errorf("an MCP server was attached to an action that asked for none: %+v", cli.calls[0].MCP)
			}
			if !reflect.DeepEqual(cli.calls[0], base.calls[0]) {
				t.Errorf("input changed:\n got %+v\nwant %+v", cli.calls[0], base.calls[0])
			}
			if len(iss.twins) != 0 {
				t.Error("a credential was issued with nothing to attach")
			}
			if _, ok := res.StateDelta["delegation_credential"]; ok {
				t.Error("StateDelta reports a delegation credential that was never issued")
			}
		})
	}
}

// The credential is for this twin, lives no longer than the run, reaches the
// adapter with the configured endpoint and only the tools asked for, and is
// gone when Act returns.
func TestKarakuriToolsAttachedWithAScopedCredential(t *testing.T) {
	cli, iss := &recordingCLI{}, newRecordingIssuer()

	res, err := attachingEnv(cli, iss).Act(context.Background(), delegateAction(t, "audit_list"))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if !res.Success {
		t.Fatalf("delegation failed: %s", res.Error)
	}

	if len(iss.twins) != 1 || iss.twins[0] != "twin-1" {
		t.Fatalf("issued for %v, want exactly once for twin-1", iss.twins)
	}
	if got := iss.timeouts[0]; got <= 0 || got > 600*time.Second {
		t.Errorf("credential timeout = %s, want within the action's 600s", got)
	}

	if len(cli.calls) != 1 {
		t.Fatalf("adapter calls = %d, want 1", len(cli.calls))
	}
	in := cli.calls[0]
	if in.TimeoutSeconds != 600 {
		t.Errorf("TimeoutSeconds = %d, want 600", in.TimeoutSeconds)
	}
	if in.MCP == nil {
		t.Fatal("no MCP server attached")
	}
	if in.MCP.URL != testMCPURL {
		t.Errorf("MCP.URL = %q, want %q", in.MCP.URL, testMCPURL)
	}
	if in.MCP.Token != testMCPToken {
		t.Error("MCP.Token is not the issued token")
	}
	if in.MCP.ServerName == "" {
		t.Error("MCP.ServerName is empty")
	}
	if !reflect.DeepEqual(in.MCP.Tools, []string{"audit_list"}) {
		t.Errorf("MCP.Tools = %v, want exactly [audit_list]", in.MCP.Tools)
	}

	if len(iss.revoked) != 1 || iss.revoked[0].PrincipalID != "principal-1" {
		t.Errorf("revoked = %+v, want the issued credential once", iss.revoked)
	}
}

// A run that fails still ends: the credential does not outlive it.
func TestCredentialRevokedWhenTheAdapterFails(t *testing.T) {
	cli, iss := &recordingCLI{err: errors.New("exit status 1")}, newRecordingIssuer()

	res, err := attachingEnv(cli, iss).Act(context.Background(), delegateAction(t, "audit_list"))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if res.Success {
		t.Error("a failed delegation reported success")
	}
	if len(cli.calls) != 1 || cli.calls[0].MCP == nil {
		t.Fatalf("adapter was not handed the attachment: %+v", cli.calls)
	}
	if len(iss.revoked) != 1 || iss.revoked[0].PrincipalID != "principal-1" {
		t.Errorf("revoked = %+v, want the issued credential once", iss.revoked)
	}
}

// Without a twin there is nothing to scope the credential to, and without an
// issuer or an endpoint there is nothing to attach. Each is said, and nothing
// runs.
func TestKarakuriToolsRefusedWithoutTwinOrIssuer(t *testing.T) {
	iss := newRecordingIssuer()
	for name, tc := range map[string]struct {
		env  *cliEnv
		want string
	}{
		"no twin":   {&cliEnv{attachMCP: true, mcpURL: testMCPURL, issuer: iss}, "twin"},
		"no issuer": {&cliEnv{twinID: "twin-1", attachMCP: true, mcpURL: testMCPURL}, "issuer"},
		"no url":    {&cliEnv{twinID: "twin-1", attachMCP: true, issuer: iss}, "karakuri_mcp_url"},
	} {
		t.Run(name, func(t *testing.T) {
			cli := &recordingCLI{}
			tc.env.id, tc.env.cli = "software.env.cli_agent", cli
			res, err := tc.env.Act(context.Background(), delegateAction(t, "audit_list"))
			if err != nil {
				t.Fatalf("act: %v", err)
			}
			if res.Success {
				t.Error("delegated without a credential it could scope")
			}
			if !strings.Contains(res.Error, tc.want) {
				t.Errorf("refusal does not mention %q: %q", tc.want, res.Error)
			}
			if len(cli.calls) != 0 {
				t.Errorf("adapter was called %d times", len(cli.calls))
			}
		})
	}
	if len(iss.twins) != 0 {
		t.Errorf("credentials issued for refused actions: %v", iss.twins)
	}
}

// The result is persisted and shown; the token is neither. What is recorded
// is that a credential existed and how far it reached.
func TestActionResultRecordsTheScopeAndNeverTheToken(t *testing.T) {
	for name, adapterErr := range map[string]error{
		"success": nil,
		"failure": fmt.Errorf("mcp config rejected for bearer %s", testMCPToken),
	} {
		t.Run(name, func(t *testing.T) {
			cli, iss := &recordingCLI{err: adapterErr}, newRecordingIssuer()

			res, err := attachingEnv(cli, iss).Act(context.Background(), delegateAction(t, "audit_list"))
			if err != nil {
				t.Fatalf("act: %v", err)
			}
			if strings.Contains(fmt.Sprintf("%v", res.StateDelta), testMCPToken) {
				t.Error("StateDelta contains the token")
			}
			if strings.Contains(res.Error, testMCPToken) {
				t.Error("Error contains the token")
			}

			cred, ok := res.StateDelta["delegation_credential"].(map[string]any)
			if !ok {
				t.Fatalf("StateDelta[delegation_credential] = %#v, want a map", res.StateDelta["delegation_credential"])
			}
			if cred["twin_id"] != "twin-1" {
				t.Errorf("twin_id = %v, want twin-1", cred["twin_id"])
			}
			if cred["read_only"] != true {
				t.Errorf("read_only = %v, want true", cred["read_only"])
			}
			if cred["expires_at"] != iss.expires.Format(time.RFC3339) {
				t.Errorf("expires_at = %v, want %s", cred["expires_at"], iss.expires.Format(time.RFC3339))
			}
		})
	}
}

// attach_karakuri_mcp is off unless it is set, and the URL is read with it.
func TestCLIMCPOptionsDefaultOff(t *testing.T) {
	for name, tc := range map[string]struct {
		opts   map[string]any
		attach bool
		url    string
	}{
		"nil":    {nil, false, ""},
		"absent": {map[string]any{"binary": "claude"}, false, ""},
		"false":  {map[string]any{"attach_karakuri_mcp": false, "karakuri_mcp_url": testMCPURL}, false, testMCPURL},
		"true":   {map[string]any{"attach_karakuri_mcp": true, "karakuri_mcp_url": testMCPURL}, true, testMCPURL},
	} {
		t.Run(name, func(t *testing.T) {
			attach, url := cliMCPOptions(tc.opts)
			if attach != tc.attach || url != tc.url {
				t.Errorf("cliMCPOptions = (%v, %q), want (%v, %q)", attach, url, tc.attach, tc.url)
			}
		})
	}
}

// The option decides what the adapter is handed. If it were read and dropped,
// on and off would delegate the same input.
func TestAttachOptionChangesTheDelegation(t *testing.T) {
	run := func(opts map[string]any) (*recordingCLI, environment.ActionResult) {
		t.Helper()
		cli := &recordingCLI{}
		env := &cliEnv{id: "software.env.cli_agent", cli: cli, twinID: "twin-1", issuer: newRecordingIssuer()}
		env.attachMCP, env.mcpURL = cliMCPOptions(opts)
		res, err := env.Act(context.Background(), delegateAction(t, "audit_list"))
		if err != nil {
			t.Fatalf("act: %v", err)
		}
		return cli, res
	}

	off, offRes := run(map[string]any{"karakuri_mcp_url": testMCPURL})
	if len(off.calls) != 0 || offRes.Success {
		t.Errorf("attachment off: adapter calls = %d, success = %v; want a refusal", len(off.calls), offRes.Success)
	}

	on, onRes := run(map[string]any{"attach_karakuri_mcp": true, "karakuri_mcp_url": testMCPURL})
	if !onRes.Success {
		t.Fatalf("attachment on: %s", onRes.Error)
	}
	if len(on.calls) != 1 || on.calls[0].MCP == nil || on.calls[0].MCP.URL != testMCPURL {
		t.Errorf("attachment on: adapter was handed %+v, want the configured MCP endpoint", on.calls)
	}
}

// The twin the credential is scoped to is the one the environment was built
// for: an Action carries no twin, BuildContext does.
func TestCLIEnvIsBuiltForItsTwin(t *testing.T) {
	reg := tools.NewRegistry()
	reg.CLIAgents.Set("recording", "stub", &recordingCLI{})

	for _, f := range softwareEnvironmentFactories(NewWithTools(reg).toolsFor, config.OwnAuthorsConfig{}, 0) {
		if f.EnvID != "software.env.cli_agent" {
			continue
		}
		built, err := f.Build(environment.BuildContext{TwinID: "twin-7"})
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		env, ok := built.(*cliEnv)
		if !ok {
			t.Fatalf("built %T, want *cliEnv", built)
		}
		if env.twinID != "twin-7" {
			t.Errorf("twinID = %q, want twin-7", env.twinID)
		}
		return
	}
	t.Fatal("no software.env.cli_agent factory")
}

// timeout_seconds is read as a positive number of seconds; anything else is
// the default.
func TestCLITimeoutSecondsOption(t *testing.T) {
	for name, tc := range map[string]struct {
		opts map[string]any
		want int
	}{
		"nil":      {nil, 0},
		"absent":   {map[string]any{"binary": "claude"}, 0},
		"int":      {map[string]any{"timeout_seconds": 1800}, 1800},
		"float":    {map[string]any{"timeout_seconds": 1800.0}, 1800},
		"zero":     {map[string]any{"timeout_seconds": 0}, 0},
		"negative": {map[string]any{"timeout_seconds": -5}, 0},
		"string":   {map[string]any{"timeout_seconds": "1800"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if got := cliTimeoutSeconds(tc.opts); got != tc.want {
				t.Errorf("cliTimeoutSeconds = %d, want %d", got, tc.want)
			}
		})
	}
}

// The configured limit is what the adapter is handed and what the delegation's
// credential is issued for; unset, both stay at the default 600s.
func TestTimeoutOptionChangesTheDelegation(t *testing.T) {
	run := func(opts map[string]any) (cliagent.DelegateInput, time.Duration) {
		t.Helper()
		cli, iss := &recordingCLI{}, newRecordingIssuer()
		env := attachingEnv(cli, iss)
		env.timeoutSeconds = cliTimeoutSeconds(opts)
		res, err := env.Act(context.Background(), delegateAction(t, "audit_list"))
		if err != nil {
			t.Fatalf("act: %v", err)
		}
		if !res.Success || len(cli.calls) != 1 || len(iss.timeouts) != 1 {
			t.Fatalf("delegation: success = %v, calls = %d, issued = %d", res.Success, len(cli.calls), len(iss.timeouts))
		}
		return cli.calls[0], iss.timeouts[0]
	}

	in, cred := run(nil)
	if in.TimeoutSeconds != 600 {
		t.Errorf("default: TimeoutSeconds = %d, want 600", in.TimeoutSeconds)
	}
	if cred <= 0 || cred > 600*time.Second {
		t.Errorf("default: credential timeout = %s, want within 600s", cred)
	}

	in, cred = run(map[string]any{"timeout_seconds": 1800})
	if in.TimeoutSeconds != 1800 {
		t.Errorf("configured: TimeoutSeconds = %d, want 1800", in.TimeoutSeconds)
	}
	if cred <= 600*time.Second || cred > 1800*time.Second {
		t.Errorf("configured: credential timeout = %s, want above 600s and within 1800s", cred)
	}
}

// delegateActionWithTools is a delegation whose params name its own tool list.
func delegateActionWithTools(t *testing.T, allowedTools ...string) environment.Action {
	a := delegateAction(t)
	list := make([]any, 0, len(allowedTools))
	for _, tool := range allowedTools {
		list = append(list, tool)
	}
	a.Params["allowed_tools"] = list
	return a
}

// An action's own list wins over the instance's, so a plan can narrow the
// tools for one task.
func TestActionToolListWinsOverTheInstanceDefault(t *testing.T) {
	cli := &recordingCLI{name: "claude_code"}
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, allowedTools: []string{"Read", "Edit", "Bash(git:*)"}}

	res, err := env.Act(context.Background(), delegateActionWithTools(t, "Read"))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if !res.Success || len(cli.calls) != 1 {
		t.Fatalf("success = %v, calls = %d; want one delegation", res.Success, len(cli.calls))
	}
	if got := cli.calls[0].AllowedTools; !reflect.DeepEqual(got, []string{"Read"}) {
		t.Errorf("AllowedTools = %v, want the action's [Read]", got)
	}
}

// A plan that forgot the field still gets the instance's list instead of an
// agent that is denied every tool.
func TestInstanceToolListAppliesWhenTheActionNamesNone(t *testing.T) {
	cli := &recordingCLI{name: "claude_code"}
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, allowedTools: []string{"Read", "Edit"}}

	res, err := env.Act(context.Background(), delegateAction(t))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if !res.Success || len(cli.calls) != 1 {
		t.Fatalf("success = %v, calls = %d; want one delegation", res.Success, len(cli.calls))
	}
	if got := cli.calls[0].AllowedTools; !reflect.DeepEqual(got, []string{"Read", "Edit"}) {
		t.Errorf("AllowedTools = %v, want the instance's [Read Edit]", got)
	}
}

// Claude Code denies every unlisted edit, shell command and web fetch, so with
// no list anywhere and no Karakuri tools the action is refused before the agent
// starts: no delegation, no credential, and an error that names the field.
func TestClaudeCodeWithNoToolListIsRefusedBeforeItStarts(t *testing.T) {
	cli, iss := &recordingCLI{name: "claude_code"}, newRecordingIssuer()
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, twinID: "twin-1",
		attachMCP: true, mcpURL: testMCPURL, issuer: iss}

	res, err := env.Act(context.Background(), delegateAction(t))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if res.Success {
		t.Fatal("delegation succeeded, want a refusal")
	}
	if len(cli.calls) != 0 {
		t.Errorf("adapter calls = %d, want 0: the agent must not start", len(cli.calls))
	}
	if len(iss.twins) != 0 {
		t.Errorf("credentials issued = %d, want 0", len(iss.twins))
	}
	if !strings.Contains(res.Error, "allowed_tools") {
		t.Errorf("Error = %q, want it to name allowed_tools", res.Error)
	}
}

// Karakuri tools alone are a working read-only delegation (Phase 34): the agent
// is allowed exactly those tools, so it is not refused for having no built-in
// list.
func TestKarakuriToolsAloneAreNotRefused(t *testing.T) {
	cli, iss := &recordingCLI{name: "claude_code"}, newRecordingIssuer()

	res, err := attachingEnv(cli, iss).Act(context.Background(), delegateAction(t, "audit_list"))
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	if !res.Success || len(cli.calls) != 1 {
		t.Fatalf("success = %v (%s), calls = %d; want one delegation", res.Success, res.Error, len(cli.calls))
	}
	if in := cli.calls[0]; len(in.AllowedTools) != 0 || in.MCP == nil {
		t.Errorf("AllowedTools = %v, MCP = %v; want no built-in list and the Karakuri MCP server", in.AllowedTools, in.MCP)
	}
}

// The instance list is copied into each delegation, so one run changing its
// input cannot change what the next run is handed.
func TestInstanceToolListIsNotSharedBetweenDelegations(t *testing.T) {
	cli := &recordingCLI{name: "claude_code"}
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, allowedTools: []string{"Read", "Edit"}}

	if _, err := env.Act(context.Background(), delegateAction(t)); err != nil {
		t.Fatalf("act: %v", err)
	}
	cli.calls[0].AllowedTools[0] = "Bash"
	if env.allowedTools[0] != "Read" {
		t.Errorf("instance list = %v after a delegation changed its copy, want it unchanged", env.allowedTools)
	}
}

// Adapters that apply their own defaults or ignore the list keep running
// without one, as before.
func TestOtherAdaptersRunWithoutAToolList(t *testing.T) {
	for _, name := range []string{"cursor_cli", "gemini_cli", "copilot_cli"} {
		t.Run(name, func(t *testing.T) {
			cli := &recordingCLI{name: name}
			env := &cliEnv{id: "software.env.cli_agent", cli: cli}

			res, err := env.Act(context.Background(), delegateAction(t))
			if err != nil {
				t.Fatalf("act: %v", err)
			}
			if !res.Success || len(cli.calls) != 1 {
				t.Errorf("success = %v, calls = %d; want one delegation", res.Success, len(cli.calls))
			}
		})
	}
}

// The instance options reach the environment the factory builds, for every
// CLI type; an option read in Act but never set at build time would pass every
// test above.
func TestCLIEnvReadsToolsAndTimeoutFromTheInstance(t *testing.T) {
	for _, typeName := range []string{"claude_code", "cursor_cli", "gemini_cli", "copilot_cli"} {
		t.Run(typeName, func(t *testing.T) {
			reg := tools.NewRegistryFromConfig(config.ToolsConfig{CLIAgents: config.SlotConfig{
				Default: "agent",
				Instances: map[string]config.InstanceConfig{
					"agent": {Type: typeName, Options: map[string]any{
						"allowed_tools":   []any{"Read", "Edit"},
						"timeout_seconds": 1800,
					}},
				},
			}})
			env := buildCLIEnv(t, reg)
			if !reflect.DeepEqual(env.allowedTools, []string{"Read", "Edit"}) {
				t.Errorf("allowedTools = %v, want [Read Edit]", env.allowedTools)
			}
			if env.timeoutSeconds != 1800 {
				t.Errorf("timeoutSeconds = %d, want 1800", env.timeoutSeconds)
			}
		})
	}
}

// buildCLIEnv builds the software.env.cli_agent environment from reg.
func buildCLIEnv(t *testing.T, reg *tools.Registry) *cliEnv {
	t.Helper()
	for _, f := range softwareEnvironmentFactories(NewWithTools(reg).toolsFor, config.OwnAuthorsConfig{}, 0) {
		if f.EnvID != "software.env.cli_agent" {
			continue
		}
		built, err := f.Build(environment.BuildContext{TwinID: "twin-7"})
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		env, ok := built.(*cliEnv)
		if !ok {
			t.Fatalf("built %T, want *cliEnv", built)
		}
		return env
	}
	t.Fatal("no software.env.cli_agent factory")
	return nil
}
