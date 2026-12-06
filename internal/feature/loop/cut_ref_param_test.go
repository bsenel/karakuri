package loop

import (
	"context"
	"testing"
	"time"
)

// targetNamingPack is a pack whose action parameter for the ref a cut action
// leaves half done is not the software pack's "branch".
type targetNamingPack struct{ manyAgentPack }

func (targetNamingPack) CutRefParam() string { return "target" }

// A stop's record of the cut action takes its ref from the parameter the
// action's pack names, not from a name the loop knows (Phase 39 step 8).
func TestACutActionTakesItsRefFromTheParameterItsPackNames(t *testing.T) {
	pack := newLifecyclePack(toolWrite)
	pack.block = true
	sc, _, _ := routedFixture(t, pack)
	sc.svc.domReg = registryWith(t, &targetNamingPack{manyAgentPack{id: "test"}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := writeAction()
	p.Actions[0].Params = map[string]any{"content": "x", "target": "karakuri/t1", "branch": "not-the-ref"}
	done := make(chan struct{})
	go func() {
		defer close(done)
		stepAct(ctx, sc, p)
	}()
	select {
	case <-pack.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the pack never received the call")
	}
	_, cut := sc.state.actions()
	cancel()
	<-done

	if cut == nil {
		t.Fatal("no action in flight while the pack ran the call")
	}
	if cut.Ref != "karakuri/t1" {
		t.Errorf("cut ref = %q, want karakuri/t1 from the parameter the pack names", cut.Ref)
	}
}

// A pack that names no such parameter leaves the ref empty, whatever its
// params hold.
func TestACutActionOfAPackNamingNoRefParameterHasNoRef(t *testing.T) {
	pack := newLifecyclePack(toolWrite)
	pack.block = true
	sc, _, _ := routedFixture(t, pack)
	sc.svc.domReg = registryWith(t, &manyAgentPack{id: "test"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		stepAct(ctx, sc, writeAction())
	}()
	select {
	case <-pack.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the pack never received the call")
	}
	_, cut := sc.state.actions()
	cancel()
	<-done

	if cut == nil || cut.Ref != "" {
		t.Errorf("cut = %+v, want an action with no ref", cut)
	}
}
