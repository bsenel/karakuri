/** An objective's status. The word is always shown; colour only repeats it. */
export function StatusPill({ status }: { status: string }) {
  const color =
    status === 'completed' ? 'green' :
    status === 'failed' || status === 'cancelled' ? 'red' :
    status === 'active' ? 'amber' : '';
  return <span className={`pill ${color}`}>{status}</span>;
}
