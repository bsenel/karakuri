/** An objective's status. The word is always shown; colour only repeats it. */
export function StatusPill({ status }: { status: string }) {
  const color =
    status === 'completed' || status === 'converged' ? 'green' :
    status === 'failed' ? 'red' :
    status === 'active' || status === 'blocked' ? 'amber' : '';
  return <span className={`pill ${color}`}>{status}</span>;
}
