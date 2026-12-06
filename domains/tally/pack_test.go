package tally_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/domains/tally"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

const (
	toolRead     capability.CapabilityID = "tally.read"
	toolSet      capability.CapabilityID = "tally.set"
	toolSnapshot capability.CapabilityID = "tally.snapshot"
	toolAtLeast  capability.CapabilityID = "tally.verify.at_least"
)

var allTools = []capability.CapabilityID{toolRead, toolSet, toolSnapshot, toolAtLeast}

func contract() domain.CallContract {
	return domain.CallContract{TwinID: "twin-1", ObjectiveID: "obj-1", LoopID: "loop-1", Pass: 1, ActionID: "a-1"}
}

// nobody names no twin, so there is nothing for the pack to look at: the
// contract under which even a sighted tally pack cannot look.
func nobody() domain.CallContract {
	c := contract()
	c.TwinID = ""
	return c
}

func call(t *testing.T, s domain.PackServer, tool capability.CapabilityID, params map[string]any) environment.ActionResult {
	t.Helper()
	res, err := s.CallTool(context.Background(), contract(), tool, params)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if !res.Success {
		t.Fatalf("%s: unsuccessful result: %s", tool, res.Error)
	}
	return res
}

// snapshot is the snapshot tool's value, which must be a non-empty string.
func snapshot(t *testing.T, s domain.PackServer) string {
	t.Helper()
	v, ok := call(t, s, toolSnapshot, nil).StateDelta["value"].(string)
	if !ok || v == "" {
		t.Fatalf("%s: value = %q, want a non-empty string", toolSnapshot, v)
	}
	return v
}

func factory(t *testing.T, p *tally.Pack) environment.Factory {
	t.Helper()
	fs := p.EnvironmentFactories()
	if len(fs) != 1 {
		t.Fatalf("environment factories = %d, want 1", len(fs))
	}
	return fs[0]
}

func envSnapshot(t *testing.T, p *tally.Pack) (environment.EnvironmentSnapshot, error) {
	t.Helper()
	env, err := factory(t, p).Build(environment.BuildContext{TwinID: "twin-1"})
	if err != nil {
		t.Fatalf("build the environment: %v", err)
	}
	return env.Snapshot(context.Background())
}

func TestTheTallyPackPassesTheServerSuite(t *testing.T) {
	server := tally.New().MCPServer()
	blind := nobody()

	results := conformance.RunServer(context.Background(), server, conformance.ServerProbe{
		Call:         contract(),
		SnapshotTool: toolSnapshot,
		Blind:        &blind,
	})

	// The pack has no tenant and no secret, so there is nothing to tell apart
	// or leak. Its one value is meant to outlive a pass, so it keeps no
	// pass-scoped work to isolate, and none of its tools runs long. Both
	// snapshot checks must be tested.
	wantDeclared := []string{
		conformance.CheckTenantSecrets, conformance.CheckSecretInResult,
		conformance.CheckIsolation, conformance.CheckCallTimeout,
	}
	all := append([]string{
		conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind, conformance.CheckLifecycleRepeat,
	}, wantDeclared...)

	var names, declared []string
	byName := map[string]conformance.Result{}
	for _, r := range results {
		names = append(names, r.Check)
		byName[r.Check] = r
		if !r.Passed {
			t.Errorf("%s failed: %s", r.Check, r.Message)
		}
		if r.Declared {
			declared = append(declared, r.Check)
		}
	}
	slices.Sort(all)
	slices.Sort(names)
	slices.Sort(declared)
	slices.Sort(wantDeclared)
	if !slices.Equal(names, all) {
		t.Errorf("checks = %v, want %v", names, all)
	}
	if !slices.Equal(declared, wantDeclared) {
		t.Errorf("declared = %v, want %v", declared, wantDeclared)
	}
	for _, check := range []string{conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind} {
		if r := byName[check]; r.Declared || !r.Passed {
			t.Errorf("%s: declared=%t passed=%t, want tested and passed: %s", check, r.Declared, r.Passed, r.Message)
		}
	}

	// The suite does not name the read and acting tools, so they are called here.
	call(t, server, toolSet, map[string]any{"value": 3})
	if got := fmt.Sprint(call(t, server, toolRead, nil).StateDelta["value"]); got != "3" {
		t.Errorf("%s = %s after setting 3", toolRead, got)
	}
}

func TestTheServerListsItsToolsInItsNamespace(t *testing.T) {
	got, err := tally.New().MCPServer().ListTools(context.Background())
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	want := slices.Clone(allTools)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}
}

func TestABlindTallyAnswersItsSnapshotWithAnErrorAndNoValue(t *testing.T) {
	pack := tally.NewBlind()
	server := pack.MCPServer()

	// The same tools as a sighted pack, so the error below comes from the
	// snapshot tool not seeing and not from the tool being absent.
	tools, err := server.ListTools(context.Background())
	if err != nil || !slices.Contains(tools, toolSnapshot) {
		t.Errorf("tools = %v, err = %v, want %s listed", tools, err, toolSnapshot)
	}

	res, err := server.CallTool(context.Background(), contract(), toolSnapshot, nil)
	if err == nil {
		t.Error("a blind snapshot returned no error")
	}
	if len(res.StateDelta) != 0 {
		t.Errorf("a blind snapshot answered with a value: %v", res.StateDelta)
	}

	blind := contract()
	results := conformance.RunServer(context.Background(), server, conformance.ServerProbe{
		Call: contract(), SnapshotTool: toolSnapshot, Blind: &blind,
	})
	for _, r := range results {
		if r.Check == conformance.CheckSnapshotBlind && (r.Declared || !r.Passed) {
			t.Errorf("%s: declared=%t passed=%t: %s", r.Check, r.Declared, r.Passed, r.Message)
		}
	}

	// Drift reads the environment, so it must be just as blind (rule 10).
	snap, err := envSnapshot(t, pack)
	if err == nil || snap.SHA != "" {
		t.Errorf("blind environment snapshot: SHA = %q, err = %v, want an empty SHA and an error", snap.SHA, err)
	}
}

func TestTheRegistryAcceptsTheTallyPackFromItsManifest(t *testing.T) {
	pack := tally.New()
	if pack.ID() != "tally" {
		t.Fatalf("pack ID = %q", pack.ID())
	}
	reg := domain.NewRegistry()
	manifest := domain.ManifestOf(pack)
	if err := reg.RegisterManifest("tally", pack.Capabilities(), manifest); err != nil {
		t.Fatalf("register: %v", err)
	}

	var ids []capability.CapabilityID
	for _, c := range reg.Capabilities() {
		ids = append(ids, c.ID)
		if c.Writes != (c.ID == toolSet) {
			t.Errorf("%s: writes = %t", c.ID, c.Writes)
		}
	}
	want := slices.Clone(allTools)
	slices.Sort(ids)
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Errorf("registered tools = %v, want %v", ids, want)
	}
	if !slices.Equal(manifest.Verifiers, []capability.CapabilityID{toolAtLeast}) {
		t.Errorf("verifiers = %v, want %s alone", manifest.Verifiers, toolAtLeast)
	}

	templates := reg.ObjectiveTemplates()
	if len(templates) != 1 || templates[0].Domain != "tally" {
		t.Fatalf("objective templates = %+v, want one of the tally domain", templates)
	}
	verified := false
	for _, c := range templates[0].SuccessCriteria {
		verified = verified || (c.Verifier == toolAtLeast && c.IsRequired())
	}
	if !verified {
		t.Errorf("template %s has no required criterion verified by %s", templates[0].ID, toolAtLeast)
	}

	f := factory(t, pack)
	serves := slices.Clone(f.Serves)
	slices.Sort(serves)
	if f.Domain != "tally" || !slices.Equal(serves, want) {
		t.Errorf("environment %s: domain %q serves %v, want tally serving %v", f.EnvID, f.Domain, serves, want)
	}
}

func TestTheVerifierIsMetAtOrAboveItsTarget(t *testing.T) {
	server := tally.New().MCPServer()
	call(t, server, toolSet, map[string]any{"value": 5})

	// A target decoded from JSON arrives as a float64, one written in Go as an int.
	for _, tc := range []struct {
		target any
		met    bool
	}{{4, true}, {float64(5), true}, {6, false}} {
		res, err := server.CallTool(context.Background(), contract(), toolAtLeast, map[string]any{"target": tc.target})
		if err != nil {
			t.Errorf("target %v: %v", tc.target, err)
			continue
		}
		if res.Success != tc.met {
			t.Errorf("target %v: met = %t, want %t (%s)", tc.target, res.Success, tc.met, res.Error)
		}
	}
}

func TestALifecycleSignalLeavesTheValueAndSnapshotUnchanged(t *testing.T) {
	pack := tally.New()
	server := pack.MCPServer()
	call(t, server, toolSet, map[string]any{"value": 7})
	before := snapshot(t, server)
	envBefore, err := envSnapshot(t, pack)
	if err != nil {
		t.Fatalf("environment snapshot: %v", err)
	}

	// The gateway sends a signal with no action and no credential, once or twice.
	signal := contract()
	signal.ActionID = ""
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, name := range []capability.CapabilityID{domain.ToolPassEnded, domain.ToolObjectiveEnded, domain.ToolObjectiveEnded} {
		res, err := server.CallTool(ctx, signal, name, nil)
		if err != nil || !res.Success {
			t.Fatalf("%s: success = %t, err = %v", name, res.Success, err)
		}
	}

	if got := fmt.Sprint(call(t, server, toolRead, nil).StateDelta["value"]); got != "7" {
		t.Errorf("value after the signals = %s, want 7", got)
	}
	if got := snapshot(t, server); got != before {
		t.Errorf("snapshot after the signals = %q, want %q", got, before)
	}
	envAfter, err := envSnapshot(t, pack)
	if err != nil || envAfter.SHA != envBefore.SHA {
		t.Errorf("environment SHA after the signals = %q (err %v), want %q", envAfter.SHA, err, envBefore.SHA)
	}
}

func TestSettingTheValueMovesBothSnapshots(t *testing.T) {
	pack := tally.New()
	server := pack.MCPServer()

	read := func() (string, environment.EnvironmentSnapshot) {
		t.Helper()
		snap, err := envSnapshot(t, pack)
		if err != nil || snap.SHA == "" {
			t.Fatalf("environment snapshot: SHA = %q, err = %v", snap.SHA, err)
		}
		value := snapshot(t, server)
		if got := fmt.Sprint(snap.State["value"]); got != value {
			t.Errorf("environment value = %q, snapshot tool = %q, want the same", got, value)
		}
		return value, snap
	}

	call(t, server, toolSet, map[string]any{"value": 1})
	first, firstEnv := read()
	again, againEnv := read()
	if again != first || againEnv.SHA != firstEnv.SHA {
		t.Errorf("snapshot moved with no change: %q/%q, then %q/%q", first, firstEnv.SHA, again, againEnv.SHA)
	}

	call(t, server, toolSet, map[string]any{"value": 2})
	moved, movedEnv := read()
	if moved == first || movedEnv.SHA == firstEnv.SHA {
		t.Errorf("snapshot did not move after a set: %q/%q", moved, movedEnv.SHA)
	}
}
