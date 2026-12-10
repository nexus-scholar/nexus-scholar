import { useEffect, useRef, useState } from 'react';

import { text } from '../research/format';

type Event = {
    sequence: number;
    event_id: string;
    encoding: string;
    event_hash: string;
    envelope_base64: string;
    truncated: boolean;
    envelope: Record<string, unknown> | null;
};
type Page = { events: Event[]; next_cursor: number | null; nonpositive_sequence_count: number };
type Verification = {
    status: 'verified' | 'failed';
    scope: string;
    tail_sequence: number | null;
    tail_hash: string | null;
    checkpoint_status: string;
    checkpoint_limitation: string;
    checks: string[];
    failure: { code: string; sequence?: number; event_id?: string } | null;
};

const button =
    'inline-flex min-h-10 items-center justify-center rounded-lg px-3.5 py-2 text-sm font-medium text-zinc-700 hover:bg-zinc-100 hover:text-zinc-950 disabled:opacity-50';

function describe(event: Event) {
    const e = event.envelope;
    if (
        !e ||
        typeof e !== 'object' ||
        Array.isArray(e) ||
        [
            'action',
            'actor_id',
            'actor_kind',
            'event_id',
            'object_id',
            'object_kind',
            'operation_id',
            'previous_hash',
            'timestamp',
            'workspace_id',
        ].some((key) => typeof e[key] !== 'string' || !e[key]) ||
        typeof e.sequence !== 'number' ||
        typeof e.payload_version !== 'number' ||
        !e.payload ||
        typeof e.payload !== 'object' ||
        Array.isArray(e.payload)
    )
        return { damaged: true, label: 'Damaged event' };
    const payload = e.payload as Record<string, unknown>;
    const label =
        e.object_kind === 'workspace' && e.action === 'created'
            ? 'Workspace created'
            : e.object_kind === 'draft' && (e.action === 'create' || e.action === 'save')
              ? `Draft ${e.action === 'create' ? 'created' : 'revision saved'}${typeof payload.revision === 'number' ? ` · revision ${payload.revision}` : ''}`
              : e.object_kind === 'protocol' && e.action === 'genesis'
                ? 'Protocol approved'
                : `${text(e.object_kind)} · ${text(e.action)}`;
    return { damaged: false, label: `${label} · ${text(e.object_id)}` };
}

function csrf() {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    if (!cookie) throw new Error('CSRF token missing. Relaunch Nexus.');
    return decodeURIComponent(cookie.slice('XSRF-TOKEN='.length));
}

async function responseError(response: Response) {
    const data = await response.json().catch(() => ({}));
    return new Error(data.detail?.message || `Request failed (${response.status}).`);
}

export default function ResearchAudit({
    workspace,
    onFailure,
    generation,
    verifyDisabled,
    onVerified,
}: {
    workspace: string;
    onFailure: () => void;
    generation: number;
    verifyDisabled: boolean;
    onVerified: (generation: number) => boolean;
}) {
    const [page, setPage] = useState<Page | null>(null);
    const [cursor, setCursor] = useState(0);
    const [previous, setPrevious] = useState<number[]>([]);
    const [loading, setLoading] = useState(true);
    const [historyError, setHistoryError] = useState('');
    const [refresh, setRefresh] = useState(0);
    const [verification, setVerification] = useState<Verification | null>(null);
    const [verifyBusy, setVerifyBusy] = useState(false);
    const [verifyError, setVerifyError] = useState('');
    const [exportBusy, setExportBusy] = useState(false);
    const [exportError, setExportError] = useState('');
    const alive = useRef(true);
    const audit = `/api/v1/research/workspaces/${encodeURIComponent(workspace)}/audit`;

    useEffect(() => {
        alive.current = true;
        return () => {
            alive.current = false;
        };
    }, []);

    useEffect(() => {
        setVerification((result) => (result?.status === 'verified' ? null : result));
        setCursor(0);
        setPrevious([]);
    }, [generation]);

    useEffect(() => {
        let active = true;
        setLoading(true);
        setHistoryError('');
        fetch(`${audit}?after=${cursor}&limit=10`, {
            credentials: 'same-origin',
            cache: 'no-store',
            headers: { Accept: 'application/json' },
        })
            .then(async (r) => {
                if (!r.ok) throw await responseError(r);
                return r.json() as Promise<Page>;
            })
            .then((result) => {
                if (active) setPage(result);
            })
            .catch((e: Error) => {
                if (active) {
                    setPage(null);
                    setHistoryError(e.message);
                }
            })
            .finally(() => {
                if (active) setLoading(false);
            });
        return () => {
            active = false;
        };
    }, [audit, cursor, refresh, generation]);

    async function verify() {
        const startedGeneration = generation;
        setVerifyBusy(true);
        setVerifyError('');
        try {
            const r = await fetch(`${audit}/verifications`, {
                method: 'POST',
                credentials: 'same-origin',
                cache: 'no-store',
                headers: { Accept: 'application/json', 'X-XSRF-TOKEN': csrf() },
            });
            if (!r.ok) throw await responseError(r);
            const result = (await r.json()) as Verification;
            if (alive.current) {
                if (result.status === 'failed') {
                    setVerification(result);
                    onFailure();
                } else if (result.status === 'verified' && result.scope === 'full' && onVerified(startedGeneration))
                    setVerification(result);
            }
        } catch (e) {
            if (alive.current) setVerifyError((e as Error).message);
        } finally {
            if (alive.current) setVerifyBusy(false);
        }
    }

    async function download() {
        setExportBusy(true);
        setExportError('');
        try {
            const r = await fetch(`${audit}/exports`, {
                method: 'POST',
                credentials: 'same-origin',
                cache: 'no-store',
                headers: { Accept: 'application/octet-stream, application/json', 'X-XSRF-TOKEN': csrf() },
            });
            if (!r.ok) throw await responseError(r);
            const blob = await r.blob();
            if (!alive.current) return;
            const url = URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = url;
            link.download = `nexus-audit-${workspace}.json`;
            link.click();
            URL.revokeObjectURL(url);
        } catch (e) {
            if (alive.current) setExportError((e as Error).message);
        } finally {
            if (alive.current) setExportBusy(false);
        }
    }

    return (
        <section className="grid min-w-0 gap-4 rounded-xl bg-white p-4 sm:p-7">
            <h2 className="text-base font-semibold tracking-tight text-zinc-950">Audit history</h2>
            <p className="text-sm text-zinc-600">
                History is unverified stored data. Verification checks the event chain, Genesis protocol and draft
                bindings, and approval receipts; it does not cover unrelated unapproved drafts.
            </p>
            <div className="flex flex-wrap gap-2">
                <button className={button} disabled={verifyBusy || verifyDisabled} onClick={() => void verify()}>
                    {verifyBusy ? 'Verifying…' : 'Verify audit'}
                </button>
                <button
                    className={button}
                    onClick={() => {
                        setCursor(0);
                        setPrevious([]);
                        setRefresh((n) => n + 1);
                    }}
                >
                    Refresh history
                </button>
                <button className={button} disabled={exportBusy} onClick={() => void download()}>
                    {exportBusy ? 'Exporting…' : 'Download event log'}
                </button>
            </div>
            <p className="text-sm text-zinc-600">
                The event log export is not a full evidence bundle; an event-only check cannot verify protocol or draft
                evidence. Event envelopes include approval receipt details that may be sensitive, even though the export
                has no standalone receipts. Share it carefully.
            </p>
            {exportError && (
                <p role="alert" className="text-red-700">
                    Export failed: {exportError}
                </p>
            )}
            {verifyError && (
                <p role="alert" className="text-red-700">
                    Verification could not be completed: {verifyError}
                </p>
            )}
            {verification && (
                <div
                    role={verification.status === 'failed' ? 'alert' : 'status'}
                    className={`rounded-xl p-4 ring-1 ${verification.status === 'failed' ? 'bg-red-50 ring-red-600/15' : 'bg-emerald-50 ring-emerald-600/15'}`}
                >
                    <strong>{verification.status === 'verified' ? 'Verified' : 'Verification failed'}</strong> · Scope:{' '}
                    {verification.scope}
                    {verification.status === 'verified' ? (
                        <p>
                            Verified tail: sequence {verification.tail_sequence} · hash{' '}
                            <span className="break-all">{verification.tail_hash}</span>
                        </p>
                    ) : (
                        <p>
                            Editing and confirmation are blocked pending recovery.{' '}
                            {verification.failure && (
                                <>
                                    Failure: {verification.failure.code} · sequence{' '}
                                    {verification.failure.sequence ?? 'unknown'} · event{' '}
                                    {verification.failure.event_id || 'unknown'}
                                </>
                            )}
                        </p>
                    )}
                    <p>
                        Checks {verification.status === 'failed' ? 'intended (not necessarily completed)' : 'performed'}
                        : {(verification.checks ?? []).join(', ')}
                    </p>
                    <p>
                        Checkpoint: {verification.checkpoint_status}. {verification.checkpoint_limitation}
                    </p>
                </div>
            )}
            {loading ? (
                <p>Loading audit history…</p>
            ) : historyError ? (
                <p role="alert" className="text-red-700">
                    History unavailable: {historyError}{' '}
                    <button className={button} onClick={() => setRefresh((n) => n + 1)}>
                        Retry
                    </button>
                </p>
            ) : (
                page && (
                    <>
                        {page.nonpositive_sequence_count > 0 && (
                            <p role="alert" className="text-red-700">
                                {page.nonpositive_sequence_count} stored entries have nonpositive sequence numbers and
                                cannot appear in these pages. Verify the audit.
                            </p>
                        )}
                        {page.events.length === 0 ? (
                            <p>No events on this page.</p>
                        ) : (
                            <ol className="grid gap-2">
                                {page.events.map((event, i) => (
                                    <li
                                        key={`${event.sequence}-${event.event_id}-${i}`}
                                        className="rounded-xl bg-zinc-50 p-4 text-sm ring-1 ring-zinc-950/[0.04]"
                                    >
                                        <strong>Sequence {event.sequence}</strong> · {describe(event).label}
                                        <p>
                                            Actor:{' '}
                                            {event.envelope && typeof event.envelope.actor_id === 'string'
                                                ? event.envelope.actor_id
                                                : 'Unavailable'}{' '}
                                            · Time:{' '}
                                            {event.envelope && typeof event.envelope.timestamp === 'string'
                                                ? event.envelope.timestamp
                                                : 'Unavailable'}
                                        </p>
                                        {(event.truncated || describe(event).damaged) && (
                                            <p className="text-red-700">
                                                {event.truncated
                                                    ? 'Truncated entry; stored bytes are incomplete.'
                                                    : 'Damaged or unparseable entry.'}
                                            </p>
                                        )}
                                        <details className="min-w-0">
                                            <summary>Event details</summary>
                                            <p className="break-all">
                                                ID: {event.event_id} · Encoding: {event.encoding} · Hash:{' '}
                                                {event.event_hash}
                                            </p>
                                            <pre className="max-w-full min-w-0 overflow-auto whitespace-pre-wrap break-all">
                                                {event.envelope
                                                    ? JSON.stringify(event.envelope, null, 2)
                                                    : event.envelope_base64}
                                            </pre>
                                        </details>
                                    </li>
                                ))}
                            </ol>
                        )}
                        <div className="flex gap-2">
                            <button
                                className={button}
                                disabled={!previous.length}
                                onClick={() => {
                                    setCursor(previous[previous.length - 1]);
                                    setPrevious(previous.slice(0, -1));
                                }}
                            >
                                Previous
                            </button>
                            <button
                                className={button}
                                disabled={page.next_cursor == null}
                                onClick={() => {
                                    if (page.next_cursor != null) {
                                        setPrevious([...previous, cursor]);
                                        setCursor(page.next_cursor);
                                    }
                                }}
                            >
                                Next
                            </button>
                        </div>
                    </>
                )
            )}
        </section>
    );
}
