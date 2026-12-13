import { useCallback, useEffect, useRef, useState } from 'react';

import type { CollectRefusal, ScreeningBatch, ScreeningCollection, ScreeningStudy } from './api';
import { base, getSettings, request } from './api';
import { button, chip, Field, primary } from './ui';

type Props = {
    workspace: string;
    reviewId: string;
    disabled?: boolean;
};

type Outcome = 'INCLUDE' | 'MAYBE' | 'EXCLUDE';

type DraftState = { outcome: Outcome; reason: string; note: string };

const key = () => crypto.randomUUID();
const outcomes: Outcome[] = ['INCLUDE', 'MAYBE', 'EXCLUDE'];

function studyTitle(study: ScreeningStudy): string {
    return study.title?.trim() ? study.title : '(no title)';
}

export default function ScreeningPanel({ workspace, reviewId, disabled = false }: Props) {
    const [batch, setBatch] = useState<ScreeningBatch | null>(null);
    const [seat, setSeat] = useState('Researcher A');
    const seatEdited = useRef(false);
    useEffect(() => {
        let cancelled = false;
        getSettings()
            .then((settings) => {
                if (!cancelled && !seatEdited.current && settings.general.default_seat) {
                    setSeat(settings.general.default_seat);
                }
            })
            .catch(() => {
                /* Default seat is a prefill convenience only. */
            });
        return () => {
            cancelled = true;
        };
    }, []);
    const [adjudicator, setAdjudicator] = useState(false);
    const [drafts, setDrafts] = useState<Record<string, DraftState>>({});
    const [collection, setCollection] = useState<ScreeningCollection | null>(null);
    const [refusals, setRefusals] = useState<CollectRefusal[]>([]);
    const [busy, setBusy] = useState(false);
    const [message, setMessage] = useState('');

    const screeningPath = `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(reviewId)}/corpus/screening-batches`;

    const reload = useCallback(
        async (batchID: string, seatValue: string, adjudicatorValue: boolean) => {
            const query = `?seat=${encodeURIComponent(seatValue)}&adjudicator=${adjudicatorValue ? 1 : 0}`;
            const view = await request<ScreeningBatch>(`${screeningPath}/${encodeURIComponent(batchID)}${query}`);
            setBatch(view);
            try {
                setCollection(
                    await request<ScreeningCollection>(`${screeningPath}/${encodeURIComponent(batchID)}/collection`),
                );
            } catch {
                setCollection(null);
            }
        },
        [screeningPath],
    );

    useEffect(() => {
        if (batch) void reload(batch.id, seat, adjudicator).catch((e) => setMessage((e as Error).message));
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [seat, adjudicator]);

    async function create() {
        setBusy(true);
        setMessage('');
        try {
            const created = await request<ScreeningBatch>(screeningPath, 'POST', '{}', key());
            setBatch(created);
            await reload(created.id, seat, adjudicator);
        } catch (e) {
            setMessage((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    function draftFor(studyID: string): DraftState {
        return drafts[studyID] ?? { outcome: 'INCLUDE', reason: '', note: '' };
    }

    function setDraft(studyID: string, patch: Partial<DraftState>) {
        setDrafts((current) => ({ ...current, [studyID]: { ...draftFor(studyID), ...patch } }));
    }

    async function run(action: () => Promise<void>) {
        setBusy(true);
        setMessage('');
        setRefusals([]);
        try {
            await action();
            if (batch) await reload(batch.id, seat, adjudicator);
        } catch (e) {
            const detail = (e as Error & { detail?: { reasons?: CollectRefusal[] } }).detail;
            if (detail?.reasons) setRefusals(detail.reasons);
            setMessage((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    async function vote(study: ScreeningStudy) {
        if (!batch) return;
        const draft = draftFor(study.id);
        const payload: Record<string, unknown> = {
            seat: seat.trim(),
            outcome: draft.outcome,
            protocol_fingerprint: batch.protocol_fingerprint,
            snapshot_fingerprint: batch.snapshot_fingerprint,
        };
        if (draft.outcome === 'EXCLUDE' && draft.reason.trim()) payload.reason_code = draft.reason.trim();
        if (draft.note.trim()) payload.note = draft.note.trim();
        if (study.own_head) payload.supersedes_id = study.own_head.id;
        await run(async () => {
            await request(
                `${screeningPath}/${encodeURIComponent(batch.id)}/studies/${encodeURIComponent(study.id)}/votes`,
                'POST',
                JSON.stringify(payload),
                key(),
            );
        });
    }

    async function adjudicate(study: ScreeningStudy) {
        if (!batch) return;
        const draft = draftFor(study.id);
        const bySeat = new Map<string, string>();
        for (const head of study.heads ?? []) {
            if (!bySeat.has(head.seat)) bySeat.set(head.seat, head.id);
        }
        const payload: Record<string, unknown> = {
            seat: seat.trim(),
            outcome: draft.outcome,
            parent_ids: [...bySeat.values()],
            protocol_fingerprint: batch.protocol_fingerprint,
            snapshot_fingerprint: batch.snapshot_fingerprint,
        };
        if (draft.outcome === 'EXCLUDE' && draft.reason.trim()) payload.reason_code = draft.reason.trim();
        if (draft.note.trim()) payload.note = draft.note.trim();
        await run(async () => {
            await request(
                `${screeningPath}/${encodeURIComponent(batch.id)}/studies/${encodeURIComponent(study.id)}/adjudications`,
                'POST',
                JSON.stringify(payload),
                key(),
            );
        });
    }

    async function collect() {
        if (!batch) return;
        await run(async () => {
            const result = await request<ScreeningCollection>(
                `${screeningPath}/${encodeURIComponent(batch.id)}/collect`,
                'POST',
                '{}',
                key(),
            );
            setCollection(result);
        });
    }

    const titleOf = (studyID: string) =>
        batch?.studies?.find((s) => s.id === studyID)
            ? studyTitle(batch.studies.find((s) => s.id === studyID) as ScreeningStudy)
            : studyID;

    return (
        <section className="grid min-w-0 gap-4" aria-label="Screening decisions">
            <p className="text-sm text-zinc-600">
                Blind screening against the accepted corpus snapshot. The seat label is a review seat, not your
                identity; your session actor is recorded by the server.
            </p>
            {!batch && (
                <div>
                    <button className={primary} disabled={busy || disabled} onClick={() => void create()}>
                        Create screening batch
                    </button>
                </div>
            )}
            {batch && (
                <p className="min-w-0 text-sm break-all text-zinc-600">
                    Batch <span className="font-mono">{batch.batch_sha256}</span> · bound to snapshot{' '}
                    <span className="font-mono">{batch.snapshot_fingerprint.slice(0, 19)}…</span>
                </p>
            )}
            {batch && (
                <div className="grid min-w-0 gap-3 sm:grid-cols-2">
                    <Field
                        label="Seat label"
                        value={seat}
                        onChange={(value) => {
                            seatEdited.current = true;
                            setSeat(value);
                        }}
                    />
                    <label className="flex items-center gap-2 text-sm font-medium text-zinc-700">
                        <input
                            type="checkbox"
                            checked={adjudicator}
                            onChange={(e) => setAdjudicator(e.target.checked)}
                            disabled={busy || disabled}
                        />
                        Adjudicator view (reveal both heads)
                    </label>
                </div>
            )}
            {message && (
                <p role="alert" className="min-w-0 break-words text-sm text-red-700">
                    {message}
                </p>
            )}
            {refusals.length > 0 && (
                <div className="grid min-w-0 gap-1" role="alert">
                    <p className="text-sm font-medium text-red-700">Collection refused:</p>
                    <ul className="grid gap-0.5">
                        {refusals.map((refusal) => (
                            <li key={refusal.study_id} className="min-w-0 text-sm break-words text-red-700">
                                {titleOf(refusal.study_id)} — {refusal.reason}: {refusal.message}
                            </li>
                        ))}
                    </ul>
                </div>
            )}
            {batch?.studies?.map((study) => {
                const draft = draftFor(study.id);
                const bySeat = new Map<string, string>();
                for (const head of study.heads ?? []) {
                    if (!bySeat.has(head.seat)) bySeat.set(head.seat, head.id);
                }
                const canAdjudicate = adjudicator && !!study.disagreement && bySeat.size === 2 && !study.adjudication;
                return (
                    <div key={study.id} className="grid min-w-0 gap-2 rounded-lg bg-zinc-50 p-3">
                        <p className="min-w-0 text-sm font-medium break-words text-zinc-950">
                            {studyTitle(study)}
                            {study.year ? ` (${study.year})` : ''}
                            {study.authors.length > 0 ? ` — ${study.authors.join(', ')}` : ''}
                        </p>
                        {study.abstract && (
                            <p className="min-w-0 text-sm break-words text-zinc-600">{study.abstract}</p>
                        )}
                        {study.own_head && (
                            <p className="flex flex-wrap items-center gap-2 text-sm text-zinc-700">
                                <span className={`${chip} bg-indigo-500/10 text-indigo-700 ring-indigo-600/20`}>
                                    Your head: {study.own_head.outcome}
                                    {study.own_head.reason_code ? ` (${study.own_head.reason_code})` : ''}
                                </span>
                                {study.conflict && (
                                    <span className="text-red-700">Conflicting heads for this seat</span>
                                )}
                            </p>
                        )}
                        {adjudicator && (study.heads?.length ?? 0) > 0 && (
                            <ul className="grid gap-0.5">
                                {study.heads?.map((head) => (
                                    <li key={head.id} className="min-w-0 text-sm break-words text-zinc-600">
                                        {head.seat}: {head.outcome}
                                        {head.reason_code ? ` (${head.reason_code})` : ''} · {head.id}
                                    </li>
                                ))}
                                {study.adjudication && (
                                    <li className="min-w-0 text-sm break-words text-emerald-700">
                                        Adjudicated: {study.adjudication.outcome} · parents{' '}
                                        {(study.adjudication.parent_ids ?? []).join(', ')}
                                    </li>
                                )}
                            </ul>
                        )}
                        {!collection && (
                            <>
                                <div className="flex flex-wrap gap-2">
                                    {outcomes.map((outcome) => (
                                        <button
                                            key={outcome}
                                            className={draft.outcome === outcome ? primary : button}
                                            disabled={busy || disabled}
                                            onClick={() => setDraft(study.id, { outcome })}
                                        >
                                            {outcome === 'INCLUDE'
                                                ? 'Include'
                                                : outcome === 'MAYBE'
                                                  ? 'Maybe'
                                                  : 'Exclude'}
                                        </button>
                                    ))}
                                </div>
                                <div className="grid min-w-0 gap-2 sm:grid-cols-2">
                                    {draft.outcome === 'EXCLUDE' && (
                                        <Field
                                            label="Reason code"
                                            value={draft.reason}
                                            onChange={(value) => setDraft(study.id, { reason: value })}
                                        />
                                    )}
                                    <Field
                                        label="Note (optional)"
                                        value={draft.note}
                                        onChange={(value) => setDraft(study.id, { note: value })}
                                    />
                                </div>
                                <div className="flex flex-wrap gap-2">
                                    <button
                                        className={button}
                                        disabled={busy || disabled || !seat.trim()}
                                        onClick={() => void vote(study)}
                                    >
                                        {study.own_head ? `Reopen as ${draft.outcome}` : `Record vote ${draft.outcome}`}
                                    </button>
                                    {canAdjudicate && (
                                        <button
                                            className={primary}
                                            disabled={busy || disabled || !seat.trim()}
                                            onClick={() => void adjudicate(study)}
                                        >
                                            Adjudicate as {draft.outcome}
                                        </button>
                                    )}
                                </div>
                            </>
                        )}
                    </div>
                );
            })}
            {batch && !collection && (
                <div>
                    <button className={primary} disabled={busy || disabled} onClick={() => void collect()}>
                        Collect screening
                    </button>
                </div>
            )}
            {collection && (
                <div className="grid min-w-0 gap-2">
                    <p className="flex flex-wrap items-center gap-2">
                        <span className={`${chip} bg-emerald-500/10 text-emerald-700 ring-emerald-600/20`}>
                            ✓ Collected
                        </span>
                        <span className="text-sm text-zinc-600">digest {collection.data_digest.slice(0, 19)}…</span>
                    </p>
                    <ul className="grid gap-1">
                        {collection.finals.map((final) => (
                            <li key={final.study_id} className="min-w-0 text-sm break-words text-zinc-700">
                                {titleOf(final.study_id)} — {final.outcome} ({final.source}; parents{' '}
                                {final.parent_event_ids.join(', ')})
                            </li>
                        ))}
                    </ul>
                </div>
            )}
        </section>
    );
}
