import { useState } from 'react';
import { api } from '@/api/client';
import { describe, useFetch } from '@/api/useApi';
import { useAuth } from '@/auth/AuthProvider';
import { Actions } from '@/auth/permissions';

interface PolicySummary {
  algorithm: string;
  limit: number;
  window: string;
  per_second: number;
}

interface QuotaSummary {
  cap: number;
  period: string;
}

interface Config {
  request: PolicySummary;
  capability: QuotaSummary;
  llm_tokens: QuotaSummary;
  adapter: QuotaSummary;
  pressure_threshold: number;
  editable: boolean;
  configured: {
    request: PolicySummary;
    capability: QuotaSummary;
    llm_tokens: QuotaSummary;
    adapter: QuotaSummary;
  };
}

interface StoredTier {
  name: string;
  cap: number;
  window?: number;
  rate?: number;
  reason: string;
  updated_by: string;
  updated_at: string;
}

const quotaTiers = [
  { name: 'llm-tokens', key: 'llm_tokens' as const, label: 'LLM tokens', unit: 'tokens per day' },
  { name: 'capability', key: 'capability' as const, label: 'Capability', unit: 'calls per day' },
  { name: 'adapter', key: 'adapter' as const, label: 'Adapter', unit: 'calls per day' },
];

/**
 * The limits themselves.
 *
 * This is the page the database-backed tiers exist for, and the pairing it
 * renders is the whole reason that change needed care: **configured** is what
 * the YAML file says and **in force** is what the server is enforcing. Once the
 * database wins, an operator reading the file is reading the seed — so the two
 * numbers appear together, always, and never one without the other.
 */
export function QuotaSettings() {
  const { can } = useAuth();
  const config = useFetch<Config>('/quota');
  const tiers = useFetch<{ stored: StoredTier[]; editable: boolean }>('/quota/tiers');
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);

  // A new action replaces whatever the last one said, good or bad.
  const report = (failure: string | null) => {
    setDone(null);
    setError(failure);
  };

  const mayEdit = can(Actions.quotaAdmin);
  const stored = new Map((tiers.data?.stored ?? []).map((t) => [t.name, t]));

  const reload = () => {
    config.reload();
    tiers.reload();
  };

  const reset = async (name: string, label: string) => {
    report(null);
    try {
      await api.del(`/quota/tiers/${encodeURIComponent(name)}`);
      setDone(`Reset the ${label} limit to configured.`);
      reload();
    } catch (e) {
      setError(`Could not reset the ${label} limit: ${describe(e)}`);
    }
  };

  const saved = (label: string) => {
    setDone(`Saved the ${label} limit.`);
    setEditing(null);
    reload();
  };

  // Live regions: text that appears on its own is silent to a screen reader.
  if (config.error) {
    return (
      <>
        <p className="error" role="alert">Could not load the quota limits: {config.error}</p>
        <button onClick={reload}>Retry</button>
      </>
    );
  }
  if (config.loading || !config.data) return <p className="muted" role="status">Loading…</p>;
  const c = config.data;

  return (
    <>
      <p className="muted small">
        The configuration file seeds these; a limit set here is stored in the database and
        takes precedence over it. That is why both numbers are shown — the file you are
        looking at is not necessarily the limit being enforced.
      </p>

      {!c.editable && (
        <p className="muted">
          This deployment keeps no database, so limits come from configuration only. An
          edit here would not survive a restart, and the server refuses one.
        </p>
      )}
      {error && <p className="error" role="alert">{error}</p>}
      {done && <p className="muted small" role="status">{done}</p>}
      {/* Without the stored tiers the page still reads as complete, but who
          changed a limit and the reset button are silently missing. */}
      {tiers.error && (
        <div className="row">
          <p className="error" role="alert">
            Could not load the limits changed here: {tiers.error}. Who changed a limit, and
            resetting it to configured, are hidden until they load.
          </p>
          <button onClick={tiers.reload}>Retry</button>
        </div>
      )}

      {quotaTiers.map((tier) => {
        const inForce = c[tier.key].cap;
        const configured = c.configured[tier.key].cap;
        const row = stored.get(tier.name);
        return (
          <div className="card" key={tier.name} style={{ marginTop: 12 }}>
            <div className="row">
              <strong>{tier.label}</strong>
              <div className="pair">
                <span>{inForce.toLocaleString()}</span>
                {configured !== inForce && (
                  <span className="was small">{configured.toLocaleString()}</span>
                )}
                <span className="muted small">{tier.unit}</span>
              </div>
              <div className="grow" />
              {mayEdit && c.editable && (
                <>
                  <button
                    className="linklike small"
                    aria-label={`change ${tier.label} limit`}
                    onClick={() => setEditing(tier.name)}
                  >
                    change
                  </button>
                  {row && (
                    <button
                      className="linklike small"
                      aria-label={`reset to configured: ${tier.label} limit`}
                      onClick={() => void reset(tier.name, tier.label)}
                    >
                      reset to configured
                    </button>
                  )}
                </>
              )}
            </div>
            {row && (
              <p className="muted small" style={{ marginTop: 4 }}>
                Set by {row.updated_by} — {row.reason}
              </p>
            )}
            {editing === tier.name && (
              <EditForm
                name={tier.name}
                label={tier.label}
                current={inForce}
                onDone={() => saved(tier.label)}
                onCancel={() => setEditing(null)}
                onError={report}
              />
            )}
          </div>
        );
      })}

      <div className="card" style={{ marginTop: 12 }}>
        <div className="row">
          <strong>Request rate</strong>
          <div className="pair">
            <span>
              {Math.round(c.request.per_second * 60)}/min, bursting to {c.request.limit}
            </span>
            {c.configured.request.limit !== c.request.limit && (
              <span className="was small">
                {Math.round(c.configured.request.per_second * 60)}/min to{' '}
                {c.configured.request.limit}
              </span>
            )}
          </div>
          <div className="grow" />
          {mayEdit && c.editable && (
            <>
              <button
                className="linklike small"
                aria-label="change Request rate limit"
                onClick={() => setEditing('request')}
              >
                change
              </button>
              {stored.has('request') && (
                <button
                  className="linklike small"
                  aria-label="reset to configured: Request rate limit"
                  onClick={() => void reset('request', 'Request rate')}
                >
                  reset to configured
                </button>
              )}
            </>
          )}
        </div>
        <p className="muted small">
          Counted by {c.request.algorithm.replace('_', ' ')}, which is not editable here:
          changing how a limit is counted is a decision about the shape of the traffic,
          not about how much of it to allow.
        </p>
        {editing === 'request' && (
          <RateForm
            perMinute={Math.round(c.request.per_second * 60)}
            burst={c.request.limit}
            onDone={() => saved('Request rate')}
            onCancel={() => setEditing(null)}
            onError={report}
          />
        )}
      </div>

      <p className="muted small" style={{ marginTop: 16 }}>
        A twin reaching {Math.round(c.pressure_threshold * 100)}% of any tier publishes a{' '}
        <code>quota_pressure</code> event, so somebody learns about a ceiling before it
        starts refusing work.
      </p>
    </>
  );
}

function EditForm({
  name,
  label,
  current,
  onDone,
  onCancel,
  onError,
}: {
  name: string;
  label: string;
  current: number;
  onDone: () => void;
  onCancel: () => void;
  onError: (message: string | null) => void;
}) {
  const [cap, setCap] = useState(String(current));
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [tried, setTried] = useState(false);

  // Only what the server refuses. Shown after a first Save, gone once right.
  const badCap = !Number.isInteger(Number(cap)) || Number(cap) <= 0;
  const badReason = !reason.trim();
  const capError = tried && badCap;
  const reasonError = tried && badReason;

  const submit = async () => {
    setTried(true);
    onError(null);
    if (badCap || badReason) return;
    setBusy(true);
    try {
      await api.put(`/quota/tiers/${encodeURIComponent(name)}`, {
        cap: Number(cap),
        reason,
      });
      onDone();
    } catch (e) {
      onError(`Could not save the ${label} limit: ${describe(e)}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="row"
      role="group"
      aria-label={`Edit ${label} limit`}
      style={{ marginTop: 8, flexWrap: 'wrap' }}
    >
      <input
        type="number"
        value={cap}
        onChange={(e) => setCap(e.target.value)}
        aria-label="New cap"
        aria-invalid={capError}
        aria-describedby={capError ? 'quota-edit-cap-error' : undefined}
      />
      <input
        placeholder="why — this changes the limit for everybody"
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        aria-label="Reason"
        aria-invalid={reasonError}
        aria-describedby={reasonError ? 'quota-edit-reason-error' : undefined}
        style={{ minWidth: 300 }}
      />
      <button className="primary" disabled={busy || !cap || !reason} onClick={() => void submit()}>
        Save
      </button>
      <button onClick={onCancel}>Cancel</button>
      {capError && (
        <p id="quota-edit-cap-error" className="error small" role="alert">
          Cap must be a whole number above 0.
        </p>
      )}
      {reasonError && (
        <p id="quota-edit-reason-error" className="error small" role="alert">
          Give a reason; spaces alone do not count.
        </p>
      )}
    </div>
  );
}

function RateForm({
  perMinute,
  burst,
  onDone,
  onCancel,
  onError,
}: {
  perMinute: number;
  burst: number;
  onDone: () => void;
  onCancel: () => void;
  onError: (message: string | null) => void;
}) {
  const [rate, setRate] = useState(String(perMinute));
  const [cap, setCap] = useState(String(burst));
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [tried, setTried] = useState(false);

  // A rate of 0 means something to the server (refill the burst once a window),
  // so only an empty or negative one is stopped. An empty field would read as 0.
  const badRate = rate.trim() === '' || Number(rate) < 0;
  const badBurst = !Number.isInteger(Number(cap)) || Number(cap) <= 0;
  const badReason = !reason.trim();
  const rateError = tried && badRate;
  const burstError = tried && badBurst;
  const reasonError = tried && badReason;

  const submit = async () => {
    setTried(true);
    onError(null);
    if (badRate || badBurst || badReason) return;
    setBusy(true);
    try {
      await api.put('/quota/tiers/request', {
        cap: Number(cap),
        window: '1m0s',
        // The server stores a per-second refill; the form asks per minute
        // because that is the unit the limit is described in everywhere else.
        rate: Number(rate) / 60,
        reason,
      });
      onDone();
    } catch (e) {
      onError(`Could not save the Request rate limit: ${describe(e)}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="row"
      role="group"
      aria-label="Edit Request rate limit"
      style={{ marginTop: 8, flexWrap: 'wrap' }}
    >
      <label className="small muted">
        per minute
        <input
          type="number"
          value={rate}
          onChange={(e) => setRate(e.target.value)}
          aria-label="Requests per minute"
          aria-invalid={rateError}
          aria-describedby={rateError ? 'quota-rate-error' : undefined}
        />
      </label>
      <label className="small muted">
        burst
        <input
          type="number"
          value={cap}
          onChange={(e) => setCap(e.target.value)}
          aria-label="Burst"
          aria-invalid={burstError}
          aria-describedby={burstError ? 'quota-burst-error' : undefined}
        />
      </label>
      <input
        placeholder="why"
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        aria-label="Reason"
        aria-invalid={reasonError}
        aria-describedby={reasonError ? 'quota-rate-reason-error' : undefined}
        style={{ minWidth: 260 }}
      />
      <button className="primary" disabled={busy || !reason} onClick={() => void submit()}>
        Save
      </button>
      <button onClick={onCancel}>Cancel</button>
      {rateError && (
        <p id="quota-rate-error" className="error small" role="alert">
          Requests per minute must be 0 or more. 0 refills the burst once a minute.
        </p>
      )}
      {burstError && (
        <p id="quota-burst-error" className="error small" role="alert">
          Burst must be a whole number above 0.
        </p>
      )}
      {reasonError && (
        <p id="quota-rate-reason-error" className="error small" role="alert">
          Give a reason; spaces alone do not count.
        </p>
      )}
    </div>
  );
}
