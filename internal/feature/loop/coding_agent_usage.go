package loop

import (
	"context"
	"log/slog"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// agentRunRecordTimeout bounds the write of one record, which runs on the
// action's path.
const agentRunRecordTimeout = 5 * time.Second

// recordAgentRuns writes one model call record for each coding agent run an
// action's result carries (Phase 54 step 1b). Only for a capability that
// declares Delegates, so no other result can write records. Best effort: the
// result never depends on it, and the write outlives a cancelled pass.
func (sc *stepContext) recordAgentRuns(ctx context.Context, capID string, runs []environment.CodingAgentRun) {
	if !sc.svc.delegates(capID) {
		return
	}
	for _, run := range runs {
		record := coreagent.ModelCallRecord{
			Call: coreagent.Call{Kind: coreagent.CallCodingAgent, ObjectiveID: string(sc.obj.ID),
				LoopID: sc.loopID, Iteration: sc.iteration},
			Provider: run.Adapter, Model: run.Model, UserBytes: run.PromptBytes, Failed: run.Failed,
			InputTokens: run.Usage.InputTokens, CacheReadTokens: run.Usage.CacheReadTokens,
			CacheWriteTokens: run.Usage.CacheWriteTokens, OutputTokens: run.Usage.OutputTokens,
			At: time.Now().UTC(),
		}
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), agentRunRecordTimeout)
		if err := sc.svc.store.RecordModelCall(writeCtx, record); err != nil {
			slog.Warn("model call not recorded",
				"kind", record.Kind, "objective", record.ObjectiveID, "loop", record.LoopID, "err", err)
		}
		cancel()
	}
}
