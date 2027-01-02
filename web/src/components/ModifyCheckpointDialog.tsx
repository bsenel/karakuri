import { useCallback, useEffect, useState } from 'react';
import { describe } from '@/api/useApi';
import type { Checkpoint, CheckpointAction, CheckpointModifications } from '@/api/types';

// ModifyCheckpointDialog collects the structured edits an operator
// applies when resolving a checkpoint with decision="modify" (Phase 13.5):
//
//  - per-action remove checkboxes (RemovedActions)
//  - free-form constraints (one per line → AddedConstraints[])
//  - operator-asserted confidence floor (RevisedConfidence)
//  - free-text rationale (Decision.Note)
//
// Submit invokes onSubmit; the parent makes the POST and refreshes.
export interface ModifyCheckpointDialogProps {
  checkpoint: Checkpoint;
  onClose: () => void;
  onSubmit: (note: string, modifications: CheckpointModifications) => Promise<void>;
}

export function ModifyCheckpointDialog({ checkpoint, onClose, onSubmit }: ModifyCheckpointDialogProps) {
  const actions: CheckpointAction[] = checkpoint.actions ?? [];
  const [dropped, setDropped] = useState<boolean[]>(() => actions.map(() => false));
  const [constraintsText, setConstraintsText] = useState('');
  const [floor, setFloor] = useState<string>('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  // Escape closes the dialog, the same as Cancel and a click on the backdrop.
  // None of the three does while a request is in flight: closing then would
  // take a failure with it.
  const dismiss = useCallback(() => {
    if (!busy) onClose();
  }, [busy, onClose]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') dismiss();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [dismiss]);

  // Submit is not inside a form, so the browser never enforces min and max.
  const floorOutOfRange = floor !== '' && !(Number(floor) >= 0 && Number(floor) <= 1);

  const toggle = (i: number) => {
    setDropped((arr) => arr.map((v, idx) => (idx === i ? !v : v)));
  };

  const submit = async () => {
    setBusy(true);
    setErr(null);
    try {
      const mods: CheckpointModifications = {};
      const removed = actions.filter((_, i) => dropped[i]).map((a) => a.capability);
      if (removed.length > 0) mods.removed_actions = removed;
      const constraints = constraintsText.split('\n').map((s) => s.trim()).filter((s) => s.length > 0);
      if (constraints.length > 0) mods.added_constraints = constraints;
      if (floor !== '') {
        const f = parseFloat(floor);
        if (!Number.isNaN(f)) mods.revised_confidence = f;
      }
      await onSubmit(note, mods);
      onClose();
    } catch (e) {
      setErr(describe(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={dismiss}>
      <div
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="modify-checkpoint-title"
        onClick={(e) => e.stopPropagation()}
      >
        <h2 id="modify-checkpoint-title">Modify checkpoint</h2>
        <p className="muted small">
          The agent will re-plan using your feedback as critique, then re-enter the bounds check.
          If it escalates again, anything but approve ends the loop.
        </p>

        {actions.length > 0 && (
          <>
            {/* Named as krk checkpoint resolve --remove-action names it, and tied
                to the checkboxes so a screen reader hears what ticking one does. */}
            <h3 id="modify-checkpoint-remove" style={{ marginTop: 16 }}>Remove actions</h3>
            <div className="col" role="group" aria-labelledby="modify-checkpoint-remove">
              {actions.map((a, i) => (
                <label key={i} className="row" style={{ alignItems: 'flex-start' }}>
                  <input
                    type="checkbox"
                    autoFocus={i === 0}
                    checked={dropped[i]}
                    onChange={() => toggle(i)}
                  />
                  <span style={{ marginLeft: 8 }}>
                    <code>{a.capability}</code>
                    {a.reason && <span className="muted small"> — {a.reason}</span>}
                  </span>
                </label>
              ))}
            </div>
          </>
        )}

        <h3 style={{ marginTop: 16 }}>Constraints</h3>
        <textarea
          autoFocus={actions.length === 0}
          aria-label="Constraints"
          value={constraintsText}
          onChange={(e) => setConstraintsText(e.target.value)}
          rows={3}
          placeholder="one per line — fed into the revise pass as critique"
        />

        <h3 style={{ marginTop: 16 }}>Confidence floor (optional)</h3>
        <input
          type="number"
          aria-label="Confidence floor (optional)"
          min={0}
          max={1}
          step={0.05}
          value={floor}
          onChange={(e) => setFloor(e.target.value)}
          placeholder={`current: ${checkpoint.confidence ?? '—'}`}
          aria-invalid={floorOutOfRange}
        />
        {floorOutOfRange && (
          <p className="error" role="alert">
            Enter a confidence between 0 and 1, for example 0.8, or leave it empty.
          </p>
        )}

        <h3 style={{ marginTop: 16 }}>Note</h3>
        <textarea
          aria-label="Note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={2}
          placeholder="free-form rationale — recorded on the audit row"
        />

        {err && <p className="pill red" role="alert" style={{ marginTop: 12 }}>{err}</p>}

        <div className="row" style={{ marginTop: 16, justifyContent: 'flex-end' }}>
          <button onClick={onClose} disabled={busy}>Cancel</button>
          <button className="primary" onClick={() => void submit()} disabled={busy || floorOutOfRange}>
            {busy ? 'Submitting…' : 'Submit modification'}
          </button>
        </div>
      </div>
    </div>
  );
}
