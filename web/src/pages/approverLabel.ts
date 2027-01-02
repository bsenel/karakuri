// The audit list and the event page word the approver from these rules, so that
// the two cannot differ.

interface Row {
  kind: string;
  escalation_reason?: string;
}

// A plan closed because nobody answered, or by a stop, was not turned down.
export function isClosed(e: Row): boolean {
  return e.escalation_reason === 'quota_question_expired' || e.escalation_reason === 'closed_by_stop';
}

// Who the row names, in the words of what they did.
export function approverLabel(e: Row, payload: unknown): string {
  if (isClosed(e)) return 'Closed by';
  // The run ends when the revised plan is not approved, whether the person
  // rejected it or asked for one change too many; the payload says which.
  if (e.escalation_reason === 'modify_loop_exceeded') {
    // The payload may be absent, unreadable text or not an object.
    const choice = (payload as { choice?: unknown } | null)?.choice;
    if (choice === 'reject') return 'Rejected by';
    return choice === 'modify' ? 'Modified by' : 'Decided by';
  }
  switch (e.kind) {
    case 'approval': return 'Approved by';
    case 'rejection': return 'Rejected by';
    case 'modification': return 'Modified by';
    // A stop names who stopped, already_delivered who answered.
    default: return 'Decided by';
  }
}
