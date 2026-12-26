import { useState } from 'react';
import { api } from '@/api/client';
import { useAuth } from '@/auth/AuthProvider';
import type { StopAllResult } from '@/api/types';
import { ReasonDialog } from './ReasonDialog';

/**
 * The one control that stops every running loop and pauses every standing
 * objective the caller may stop, through POST /stop-all (Phase 37 step 6).
 *
 * Offered to a principal who may do either, since the server stops what the
 * caller may stop and names the rest as not reached. The answer is shown in
 * full, so a caller whose scope is narrower than the deployment is never left
 * thinking everything stopped.
 */
export function StopAllControl() {
  const { can } = useAuth();
  const [open, setOpen] = useState(false);
  const [result, setResult] = useState<StopAllResult | null>(null);

  if (!can('loop:stop') && !can('objective:pause')) return null;

  const stopAll = async (reason: string) => {
    setResult(await api.post<StopAllResult>('/stop-all', { reason }));
  };

  return (
    <>
      <button className="small" onClick={() => setOpen(true)}>Stop all</button>
      {open && (
        <ReasonDialog
          title="Stop every loop"
          confirmLabel="Stop everything"
          onClose={() => setOpen(false)}
          onConfirm={stopAll}
        />
      )}
      {/* Mounted before the answer arrives, so a screen reader announces the
          summary when it fills in; the dialog has closed by then and nothing
          else tells somebody who cannot see the card that the stop happened. */}
      <div role="status" aria-label="Stop-all result">
        {result && <StopAllSummary result={result} onClose={() => setResult(null)} />}
      </div>
    </>
  );
}

function StopAllSummary({ result, onClose }: { result: StopAllResult; onClose: () => void }) {
  const loops = result.loops_stopped ?? [];
  const objectives = result.objectives_paused ?? [];
  const notReached = result.not_reached ?? [];
  const nothing = loops.length === 0 && objectives.length === 0;

  return (
    <div className="card small" style={{ position: 'absolute', right: 16, top: 48, zIndex: 10, maxWidth: 420 }}>
      {/* An empty answer is an all-clear only when everything was reached. */}
      {nothing && (
        <p>
          {notReached.length === 0
            ? 'Nothing was stopped or paused: no loop was running.'
            : 'Nothing was stopped or paused. The items listed below were not reached and may still be running.'}
        </p>
      )}
      {loops.length > 0 && (
        <>
          <h4>Loops stopped</h4>
          <ul aria-label="Loops stopped">
            {loops.map((l) => <li key={l.loop_id} className="mono">{l.loop_id}</li>)}
          </ul>
        </>
      )}
      {objectives.length > 0 && (
        <>
          <h4>Objectives paused</h4>
          <ul aria-label="Objectives paused">
            {objectives.map((o) => (
              <li key={o.objective_id}>
                <span className="mono">{o.objective_id}</span>
                {o.pass_cancelled && <span className="muted"> · pass cancelled</span>}
              </li>
            ))}
          </ul>
        </>
      )}
      {notReached.length > 0 && (
        <>
          <h4>Not reached</h4>
          <ul aria-label="Not reached">
            {notReached.map((n) => (
              <li key={`${n.kind}:${n.id}`}>
                {n.kind} <span className="mono">{n.id}</span>: {n.reason}
              </li>
            ))}
          </ul>
        </>
      )}
      <div className="row" style={{ justifyContent: 'flex-end' }}>
        <button className="linklike small" onClick={onClose}>Dismiss</button>
      </div>
    </div>
  );
}
