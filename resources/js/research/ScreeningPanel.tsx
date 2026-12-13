import { useCallback, useEffect, useRef, useState } from 'react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';

import type { CollectRefusal, ScreeningBatch, ScreeningCollection, ScreeningStudy } from './api';
import { base, getSettings, request } from './api';

type Props = {
    workspace: string;
    reviewId: string;
    disabled?: boolean;
};

type Outcome = 'INCLUDE' | 'MAYBE' | 'EXCLUDE';

type DraftState = { outcome: Outcome; reason: string; note: string };

const key = () => crypto.randomUUID();
const outcomes: Outcome[] = ['INCLUDE', 'MAYBE', 'EXCLUDE'];

function outcomeLabel(outcome: Outcome): string {
    return outcome === 'INCLUDE' ? 'Include' : outcome === 'MAYBE' ? 'Maybe' : 'Exclude';
}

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

    const titleOf = (studyID: string) => {
        const study = batch?.studies?.find((s) => s.id === studyID);
        return study ? studyTitle(study) : studyID;
    };

    return (
        <section className="flex min-w-0 flex-col gap-4" aria-label="Screening decisions">
            <p className="text-sm text-muted-foreground">
                Blind screening against the accepted corpus snapshot. The seat label is a review seat, not your
                identity; your session actor is recorded by the server.
            </p>
            {!batch && (
                <div>
                    <Button disabled={busy || disabled} onClick={() => void create()}>
                        {busy && <Spinner />}
                        Create screening batch
                    </Button>
                </div>
            )}
            {batch && (
                <p className="min-w-0 text-sm break-all text-muted-foreground">
                    Batch <span className="font-mono">{batch.batch_sha256}</span> · bound to snapshot{' '}
                    <span className="font-mono">{batch.snapshot_fingerprint.slice(0, 19)}…</span>
                </p>
            )}
            {batch && (
                <div className="grid min-w-0 gap-3 sm:grid-cols-2">
                    <Field>
                        <FieldLabel htmlFor="screening-seat">Seat label</FieldLabel>
                        <Input
                            id="screening-seat"
                            value={seat}
                            onChange={(e) => {
                                seatEdited.current = true;
                                setSeat(e.target.value);
                            }}
                        />
                    </Field>
                    <Field orientation="horizontal" className="items-start">
                        <Checkbox
                            id="screening-adjudicator"
                            checked={adjudicator}
                            onCheckedChange={(checked) => setAdjudicator(checked)}
                            disabled={busy || disabled}
                        />
                        <div className="flex min-w-0 flex-col gap-1">
                            <FieldLabel htmlFor="screening-adjudicator">Adjudicator view</FieldLabel>
                            <FieldDescription>Reveal both seat heads and enable adjudication.</FieldDescription>
                        </div>
                    </Field>
                </div>
            )}
            {message && (
                <Alert variant="destructive">
                    <AlertDescription className="min-w-0 break-words">{message}</AlertDescription>
                </Alert>
            )}
            {refusals.length > 0 && (
                <Alert variant="destructive">
                    <AlertTitle>Collection refused</AlertTitle>
                    <AlertDescription>
                        <ul className="flex flex-col gap-0.5">
                            {refusals.map((refusal) => (
                                <li key={refusal.study_id} className="min-w-0 break-words">
                                    {titleOf(refusal.study_id)} — {refusal.reason}: {refusal.message}
                                </li>
                            ))}
                        </ul>
                    </AlertDescription>
                </Alert>
            )}
            {batch?.studies?.map((study) => {
                const draft = draftFor(study.id);
                const bySeat = new Map<string, string>();
                for (const head of study.heads ?? []) {
                    if (!bySeat.has(head.seat)) bySeat.set(head.seat, head.id);
                }
                const canAdjudicate =
                    adjudicator && !!study.disagreement && bySeat.size === 2 && !study.adjudication;
                return (
                    <div key={study.id} className="flex min-w-0 flex-col gap-2 rounded-lg bg-muted/50 p-3">
                        <p className="min-w-0 text-sm font-medium break-words">
                            {studyTitle(study)}
                            {study.year ? ` (${study.year})` : ''}
                            {study.authors.length > 0 ? ` — ${study.authors.join(', ')}` : ''}
                        </p>
                        {study.abstract && (
                            <p className="min-w-0 text-sm break-words text-muted-foreground">{study.abstract}</p>
                        )}
                        {study.own_head && (
                            <p className="flex flex-wrap items-center gap-2 text-sm">
                                <Badge variant="secondary">
                                    Your head: {study.own_head.outcome}
                                    {study.own_head.reason_code ? ` (${study.own_head.reason_code})` : ''}
                                </Badge>
                                {study.conflict && <span className="text-destructive">Conflicting heads for this seat</span>}
                            </p>
                        )}
                        {adjudicator && (study.heads?.length ?? 0) > 0 && (
                            <ul className="flex flex-col gap-0.5">
                                {study.heads?.map((head) => (
                                    <li key={head.id} className="min-w-0 text-sm break-words text-muted-foreground">
                                        {head.seat}: {head.outcome}
                                        {head.reason_code ? ` (${head.reason_code})` : ''} · {head.id}
                                    </li>
                                ))}
                                {study.adjudication && (
                                    <li className="min-w-0 text-sm break-words">
                                        <Badge>Adjudicated: {study.adjudication.outcome}</Badge> parents{' '}
                                        {(study.adjudication.parent_ids ?? []).join(', ')}
                                    </li>
                                )}
                            </ul>
                        )}
                        {!collection && (
                            <>
                                <div className="flex flex-wrap gap-2">
                                    {outcomes.map((outcome) => (
                                        <Button
                                            key={outcome}
                                            size="sm"
                                            variant={draft.outcome === outcome ? 'default' : 'outline'}
                                            disabled={busy || disabled}
                                            onClick={() => setDraft(study.id, { outcome })}
                                        >
                                            {outcomeLabel(outcome)}
                                        </Button>
                                    ))}
                                </div>
                                <div className="grid min-w-0 gap-2 sm:grid-cols-2">
                                    {draft.outcome === 'EXCLUDE' && (
                                        <Field>
                                            <FieldLabel htmlFor={`screening-${study.id}-reason`}>Reason code</FieldLabel>
                                            <Input
                                                id={`screening-${study.id}-reason`}
                                                value={draft.reason}
                                                onChange={(e) => setDraft(study.id, { reason: e.target.value })}
                                            />
                                            <FieldDescription>Required when excluding.</FieldDescription>
                                        </Field>
                                    )}
                                    <Field>
                                        <FieldLabel htmlFor={`screening-${study.id}-note`}>Note (optional)</FieldLabel>
                                        <Input
                                            id={`screening-${study.id}-note`}
                                            value={draft.note}
                                            onChange={(e) => setDraft(study.id, { note: e.target.value })}
                                        />
                                    </Field>
                                </div>
                                <div className="flex flex-wrap gap-2">
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        disabled={busy || disabled || !seat.trim()}
                                        onClick={() => void vote(study)}
                                    >
                                        {study.own_head ? `Reopen as ${draft.outcome}` : `Record vote ${draft.outcome}`}
                                    </Button>
                                    {canAdjudicate && (
                                        <Button
                                            size="sm"
                                            disabled={busy || disabled || !seat.trim()}
                                            onClick={() => void adjudicate(study)}
                                        >
                                            Adjudicate as {draft.outcome}
                                        </Button>
                                    )}
                                </div>
                            </>
                        )}
                    </div>
                );
            })}
            {batch && !collection && (
                <div>
                    <Button disabled={busy || disabled} onClick={() => void collect()}>
                        {busy && <Spinner />}
                        Collect screening
                    </Button>
                </div>
            )}
            {collection && (
                <div className="flex min-w-0 flex-col gap-2">
                    <p className="flex flex-wrap items-center gap-2">
                        <Badge>✓ Collected</Badge>
                        <span className="text-sm text-muted-foreground">
                            digest {collection.data_digest.slice(0, 19)}…
                        </span>
                    </p>
                    <ul className="flex flex-col gap-1">
                        {collection.finals.map((final) => (
                            <li key={final.study_id} className="min-w-0 text-sm break-words text-muted-foreground">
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
