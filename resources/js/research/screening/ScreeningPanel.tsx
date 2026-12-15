import type { ReactNode, RefObject } from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertTriangle, Check, HelpCircle, SkipForward, Undo2 } from 'lucide-react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';

import type { CollectRefusal, Problem, ScreeningBatch, ScreeningCollection, ScreeningStudy } from '../api';
import { base, getSettings, request } from '../api';
import DecisionColumn, { type Failure } from './DecisionColumn';
import QueueRail from './QueueRail';
import RecordPane from './RecordPane';
import {
    Eyebrow,
    Kbd,
    OutcomeBadge,
    asOutcome,
    batchCounts,
    emptyDraft,
    formatWhen,
    inView,
    parentHeads,
    queueViews,
    reasonProblem,
    studyFacts,
    studyTitle,
    type BatchCounts,
    type Draft,
    type Outcome,
    type QueueView,
} from './parts';

type Props = {
    workspace: string;
    reviewId: string;
    title?: string;
    active?: boolean;
    disabled?: boolean;
};

const key = () => crypto.randomUUID();

export default function ScreeningPanel({ workspace, reviewId, title, active = true, disabled = false }: Props) {
    const [batch, setBatch] = useState<ScreeningBatch | null>(null);
    const [collection, setCollection] = useState<ScreeningCollection | null>(null);
    const [seat, setSeat] = useState('Researcher A');
    const seatEdited = useRef(false);
    const [adjudicator, setAdjudicator] = useState(false);
    const [view, setView] = useState<QueueView>('need');
    const [selectedId, setSelectedId] = useState<string | null>(null);
    const [drafts, setDrafts] = useState<Record<string, Draft>>({});
    const [busy, setBusy] = useState(false);
    const [failure, setFailure] = useState<Failure | null>(null);
    const [refusals, setRefusals] = useState<CollectRefusal[]>([]);
    const [live, setLive] = useState('');
    const [collectOpen, setCollectOpen] = useState(false);
    const [helpOpen, setHelpOpen] = useState(false);
    const [skipped, setSkipped] = useState<Set<string>>(new Set());
    const [focusTick, setFocusTick] = useState(0);
    const [reasonTick, setReasonTick] = useState(0);

    const seatRef = useRef<HTMLInputElement>(null);
    const reasonRef = useRef<HTMLInputElement>(null);
    const titleRef = useRef<HTMLHeadingElement>(null);
    const handoffRef = useRef<HTMLHeadingElement>(null);
    const reasonFocus = useRef(false);
    const loadSeq = useRef(0);

    const screeningPath = `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(reviewId)}/corpus/screening-batches`;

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

    const reload = useCallback(
        async (batchID: string, seatValue: string, adjudicatorValue: boolean) => {
            const seq = ++loadSeq.current;
            const query = `?seat=${encodeURIComponent(seatValue)}&adjudicator=${adjudicatorValue ? 1 : 0}`;
            const next = await request<ScreeningBatch>(`${screeningPath}/${encodeURIComponent(batchID)}${query}`);
            if (seq === loadSeq.current) setBatch(next);
            try {
                const nextCollection = await request<ScreeningCollection>(
                    `${screeningPath}/${encodeURIComponent(batchID)}/collection`,
                );
                if (seq === loadSeq.current) setCollection(nextCollection);
            } catch {
                if (seq === loadSeq.current) setCollection(null);
            }
            return next;
        },
        [screeningPath],
    );

    const batchIdRef = useRef<string | null>(null);
    batchIdRef.current = batch?.id ?? null;
    useEffect(() => {
        const id = batchIdRef.current;
        if (!id) return;
        const timer = window.setTimeout(() => {
            void reload(id, seat, adjudicator)
                .then((fresh) => {
                    if (!resetSelection.current) return;
                    resetSelection.current = false;
                    const first = (fresh.studies ?? []).find((study) => inView(study, viewRef.current, adjudicator));
                    setSelectedId(first?.id ?? null);
                })
                .catch((error: Error) => setFailure({ message: error.message }));
        }, 250);
        return () => window.clearTimeout(timer);
    }, [seat, adjudicator, reload]);

    const seatInitial = useRef(true);
    useEffect(() => {
        if (seatInitial.current) {
            seatInitial.current = false;
            return;
        }
        setDrafts({});
    }, [seat]);

    const studies = useMemo(() => batch?.studies ?? [], [batch]);
    const counts = useMemo(() => batchCounts(studies, adjudicator), [studies, adjudicator]);
    const viewItems = useMemo(
        () => studies.filter((study) => inView(study, view, adjudicator)),
        [studies, view, adjudicator],
    );
    const selected = useMemo(() => {
        if (selectedId) {
            const match = studies.find((study) => study.id === selectedId);
            if (match) return match;
        }
        return viewItems[0] ?? null;
    }, [studies, selectedId, viewItems]);
    const viewLabel = queueViews.find((entry) => entry.key === view)?.label ?? 'All';
    const selectedDraft = selected ? (drafts[selected.id] ?? emptyDraft) : emptyDraft;

    const ownDecided = studies.filter((study) => study.own_head).length;
    const adjudicated = studies.filter((study) => study.adjudication).length;
    const overallDecided = studies.filter((study) => studyFacts(study).decided).length;
    const total = studies.length;
    const position = useMemo(() => {
        if (!selected) return null;
        const index = viewItems.findIndex((study) => study.id === selected.id);
        return index >= 0 ? { index, total: viewItems.length } : null;
    }, [selected, viewItems]);
    const parents = selected ? parentHeads(selected) : [];

    const viewItemsRef = useRef(viewItems);
    viewItemsRef.current = viewItems;
    const viewRef = useRef(view);
    viewRef.current = view;
    const resetSelection = useRef(false);

    const locked = busy || disabled || !!collection;

    function draftFor(study: ScreeningStudy): Draft {
        return drafts[study.id] ?? emptyDraft;
    }

    function setDraft(studyID: string, patch: Partial<Draft>) {
        setDrafts((current) => {
            const baseDraft = current[studyID] ?? emptyDraft;
            return { ...current, [studyID]: { ...baseDraft, ...patch } };
        });
    }

    function requestTitleFocus() {
        setFocusTick((tick) => tick + 1);
    }

    function requestReasonFocus() {
        reasonFocus.current = true;
        setReasonTick((tick) => tick + 1);
    }

    function afterDecision(studyID: string, fresh: ScreeningBatch, lead: string) {
        setDrafts((current) => {
            if (!(studyID in current)) return current;
            const next = { ...current };
            delete next[studyID];
            return next;
        });
        const order = viewItemsRef.current.map((study) => study.id);
        const at = order.indexOf(studyID);
        const rotated = at >= 0 ? [...order.slice(at + 1), ...order.slice(0, at)] : [];
        const freshIds = (fresh.studies ?? [])
            .filter((study) => inView(study, view, adjudicator))
            .map((study) => study.id);
        const nextId = rotated.find((id) => freshIds.includes(id)) ?? freshIds[0] ?? null;
        setSelectedId(nextId);
        const k = nextId ? freshIds.indexOf(nextId) + 1 : 0;
        setLive(freshIds.length > 0 ? `${lead} Study ${k} of ${freshIds.length}.` : `${lead} The queue is clear.`);
        requestTitleFocus();
    }

    async function create() {
        setBusy(true);
        setFailure(null);
        try {
            const created = await request<ScreeningBatch>(screeningPath, 'POST', '{}', key());
            setBatch(created);
            const loaded = await reload(created.id, seat, adjudicator);
            setSelectedId(loaded.studies?.[0]?.id ?? null);
        } catch (error) {
            setFailure({ message: (error as Error).message });
        } finally {
            setBusy(false);
        }
    }

    function move(step: number) {
        if (viewItems.length === 0) return;
        const anchor = selected?.id ?? '';
        const index = viewItems.findIndex((study) => study.id === anchor);
        const nextIndex =
            index >= 0 ? (index + step + viewItems.length) % viewItems.length : step > 0 ? 0 : viewItems.length - 1;
        const next = viewItems[nextIndex];
        if (!next) return;
        setSelectedId(next.id);
        setFailure(null);
        requestTitleFocus();
    }

    function skip() {
        if (!selected) return;
        setSkipped((current) => new Set(current).add(selected.id));
        setLive('Skipped. Nothing was recorded.');
        move(1);
    }

    function changeView(next: QueueView) {
        setView(next);
        setSelectedId(null);
        setFailure(null);
    }

    function toggleAdjudicator(next: boolean) {
        resetSelection.current = true;
        setAdjudicator(next);
        if (!next && view === 'disagreements') setView('need');
        setFailure(null);
    }

    function reopenWith(study: ScreeningStudy, outcome: Outcome) {
        const head = study.own_head;
        const current = draftFor(study);
        if (head && !current.editing) {
            setDraft(study.id, {
                outcome,
                reason: outcome === 'EXCLUDE' ? (head.reason_code ?? '') : '',
                note: head.note ?? '',
                editing: true,
                supersedeId: head.id,
            });
            setLive('Decision reopened for change.');
        } else {
            setDraft(study.id, { outcome });
        }
        if (outcome === 'EXCLUDE') requestReasonFocus();
        setFailure(null);
    }

    function reopen() {
        if (!selected || !selected.own_head || locked) return;
        const outcome = asOutcome(selected.own_head.outcome) ?? 'INCLUDE';
        reopenWith(selected, outcome);
    }

    function chooseFromBar(outcome: Outcome) {
        const study = selected;
        if (!study || locked) return;
        if (outcome === 'EXCLUDE') {
            reopenWith(study, 'EXCLUDE');
            return;
        }
        if (adjudicator) {
            setDraft(study.id, { outcome });
            setLive(`Outcome set to ${outcome}. Record a vote or adjudicate.`);
            return;
        }
        if (study.own_head && !draftFor(study).editing) {
            reopenWith(study, outcome);
            return;
        }
        void submitVote(study, outcome);
    }

    function chooseOutcome(outcome: Outcome) {
        if (!selected) return;
        setDraft(selected.id, { outcome });
        if (outcome === 'EXCLUDE') requestReasonFocus();
        setFailure(null);
    }

    async function submitVote(study: ScreeningStudy, outcome: Outcome) {
        if (!batch || busy || disabled || collection) return;
        const label = seat.trim();
        if (!label) {
            setFailure({ message: 'Provide a seat label before recording a decision.', field: 'seat' });
            seatRef.current?.focus();
            return;
        }
        const current = draftFor(study);
        const reason = outcome === 'EXCLUDE' ? current.reason.trim() : '';
        if (outcome === 'EXCLUDE') {
            const problem = reasonProblem(reason);
            if (problem) {
                setFailure({ message: problem, field: 'reason_code' });
                requestReasonFocus();
                return;
            }
        }
        const payload: Record<string, unknown> = {
            seat: label,
            outcome,
            protocol_fingerprint: batch.protocol_fingerprint,
            snapshot_fingerprint: batch.snapshot_fingerprint,
        };
        if (outcome === 'EXCLUDE') payload.reason_code = reason;
        if (current.note.trim()) payload.note = current.note.trim();
        const supersede = current.supersedeId || study.own_head?.id;
        if (supersede) payload.supersedes_id = supersede;
        setBusy(true);
        setFailure(null);
        setRefusals([]);
        try {
            await request(
                `${screeningPath}/${encodeURIComponent(batch.id)}/studies/${encodeURIComponent(study.id)}/votes`,
                'POST',
                JSON.stringify(payload),
                key(),
            );
            const fresh = await reload(batch.id, seat, adjudicator);
            afterDecision(study.id, fresh, 'Decision saved.');
        } catch (error) {
            const problem = error as Error & { detail?: Problem };
            setFailure({ message: problem.message, field: problem.detail?.field, code: problem.detail?.code });
        } finally {
            setBusy(false);
        }
    }

    async function adjudicate(study: ScreeningStudy) {
        if (!batch || busy || disabled || collection) return;
        const label = seat.trim();
        if (!label) {
            setFailure({ message: 'Provide a seat label before adjudicating.', field: 'seat' });
            seatRef.current?.focus();
            return;
        }
        const current = draftFor(study);
        if (!current.outcome) {
            setFailure({ message: 'Choose an outcome before adjudicating.' });
            return;
        }
        const reason = current.outcome === 'EXCLUDE' ? current.reason.trim() : '';
        if (current.outcome === 'EXCLUDE') {
            const problem = reasonProblem(reason);
            if (problem) {
                setFailure({ message: problem, field: 'reason_code' });
                requestReasonFocus();
                return;
            }
        }
        const seatHeads = parentHeads(study);
        if (seatHeads.length !== 2) {
            setFailure({ message: 'Adjudication needs the current head of two distinct seats.' });
            return;
        }
        const payload: Record<string, unknown> = {
            seat: label,
            outcome: current.outcome,
            parent_ids: seatHeads.map((head) => head.id),
            protocol_fingerprint: batch.protocol_fingerprint,
            snapshot_fingerprint: batch.snapshot_fingerprint,
        };
        if (reason) payload.reason_code = reason;
        if (current.note.trim()) payload.note = current.note.trim();
        setBusy(true);
        setFailure(null);
        setRefusals([]);
        try {
            await request(
                `${screeningPath}/${encodeURIComponent(batch.id)}/studies/${encodeURIComponent(study.id)}/adjudications`,
                'POST',
                JSON.stringify(payload),
                key(),
            );
            await reload(batch.id, seat, adjudicator);
            setDrafts((current) => {
                if (!(study.id in current)) return current;
                const next = { ...current };
                delete next[study.id];
                return next;
            });
            setSelectedId(study.id);
            setLive('Adjudication saved.');
            requestTitleFocus();
        } catch (error) {
            const problem = error as Error & { detail?: Problem };
            setFailure({ message: problem.message, field: problem.detail?.field, code: problem.detail?.code });
        } finally {
            setBusy(false);
        }
    }

    async function collect() {
        if (!batch || busy) return;
        setCollectOpen(false);
        setBusy(true);
        setFailure(null);
        setRefusals([]);
        try {
            const result = await request<ScreeningCollection>(
                `${screeningPath}/${encodeURIComponent(batch.id)}/collect`,
                'POST',
                '{}',
                key(),
            );
            setCollection(result);
            setLive('Screening collected.');
        } catch (error) {
            const problem = error as Error & { detail?: Problem };
            if (problem.detail?.reasons) setRefusals(problem.detail.reasons);
            setFailure({ message: problem.message, code: problem.detail?.code });
        } finally {
            setBusy(false);
        }
    }

    // Enter confirms the reason from the exclude field; every other shortcut is
    // off while typing in an input, textarea or select.
    function handleKey(event: KeyboardEvent) {
        const target = event.target instanceof HTMLElement ? event.target : null;
        const typing =
            !!target &&
            (target.tagName === 'INPUT' ||
                target.tagName === 'TEXTAREA' ||
                target.tagName === 'SELECT' ||
                target.isContentEditable);
        if (event.ctrlKey || event.metaKey || event.altKey) return;

        if (helpOpen || collectOpen) {
            if (event.key === 'Escape') {
                event.preventDefault();
                setHelpOpen(false);
                setCollectOpen(false);
            }
            return;
        }

        if (event.key === 'Enter' && selected && reasonRef.current && target === reasonRef.current) {
            if (selectedDraft.outcome === 'EXCLUDE' && !reasonProblem(selectedDraft.reason)) {
                event.preventDefault();
                void submitVote(selected, 'EXCLUDE');
            }
            return;
        }

        if (typing) return;

        if (event.key === '?') {
            event.preventDefault();
            setHelpOpen(true);
            return;
        }
        if (!batch) return;
        const lower = event.key.toLowerCase();
        if (lower === 'i') {
            event.preventDefault();
            chooseFromBar('INCLUDE');
        } else if (lower === 'm') {
            event.preventDefault();
            chooseFromBar('MAYBE');
        } else if (lower === 'e') {
            event.preventDefault();
            if (selected && !locked) reopenWith(selected, 'EXCLUDE');
        } else if (lower === 's') {
            event.preventDefault();
            skip();
        } else if (lower === 'n' || lower === 'j') {
            event.preventDefault();
            move(1);
        } else if (lower === 'k') {
            event.preventDefault();
            move(-1);
        } else if (lower === 'z') {
            event.preventDefault();
            reopen();
        }
    }

    const keyHandler = useRef(handleKey);
    keyHandler.current = handleKey;
    useEffect(() => {
        if (!active) return;
        const listener = (event: KeyboardEvent) => keyHandler.current(event);
        window.addEventListener('keydown', listener);
        return () => window.removeEventListener('keydown', listener);
    }, [active]);

    useEffect(() => {
        if (!reasonFocus.current) return;
        if (selectedDraft.outcome !== 'EXCLUDE') return;
        reasonFocus.current = false;
        reasonRef.current?.focus();
        reasonRef.current?.select();
    }, [selectedDraft.outcome, selectedId, reasonTick]);

    useEffect(() => {
        if (focusTick === 0) return;
        if (selected) titleRef.current?.focus();
        else handoffRef.current?.focus();
        // Focus follows the tick, not every render.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [focusTick]);

    const titleOf = (studyID: string) => {
        const study = studies.find((entry) => entry.id === studyID);
        return study ? studyTitle(study) : studyID;
    };

    return (
        <section className="flex min-w-0 flex-col gap-4" aria-label="Screening decisions">
            <p role="status" aria-live="polite" data-live-region className="sr-only">
                {live}
            </p>

            <header className="flex min-w-0 flex-col gap-2 border-b border-border pb-4">
                <div className="flex flex-wrap items-end justify-between gap-3">
                    <div className="min-w-0">
                        <Eyebrow>Screening</Eyebrow>
                        <h2 id="screening-view-title" className="font-serif text-4xl leading-none">
                            Screening
                        </h2>
                        {title && <p className="mt-1 text-sm text-muted-foreground">{title}</p>}
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {batch && (
                            <span className="rounded-full border border-border px-2.5 py-0.5 text-[11px] font-medium text-muted-foreground">
                                Blind · seat-bound
                            </span>
                        )}
                        {collection && (
                            <span className="rounded-full border border-emerald-300 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-900">
                                Collected
                            </span>
                        )}
                        <Button variant="ghost" size="sm" onClick={() => setHelpOpen(true)} aria-haspopup="dialog">
                            <HelpCircle aria-hidden="true" /> Shortcuts <Kbd>?</Kbd>
                        </Button>
                    </div>
                </div>
            </header>

            {!batch ? (
                <section className="rounded-xl border border-border bg-card p-5">
                    <Eyebrow>New batch</Eyebrow>
                    <h3 className="mt-1 font-serif text-3xl">Set up blind screening</h3>
                    <p className="mt-2 max-w-prose text-sm text-muted-foreground">
                        A screening batch is bound to the accepted corpus snapshot and the approved protocol. Each seat
                        screens blind; the server records your session actor.
                    </p>
                    <Button className="mt-4" disabled={busy || disabled} onClick={() => void create()}>
                        {busy && <Spinner />}
                        Create screening batch
                    </Button>
                </section>
            ) : (
                <>
                    <div className="rounded-xl border border-border bg-card px-3 py-2.5">
                        <p className="text-xs break-all text-muted-foreground">
                            Batch <span className="font-mono">{batch.batch_sha256}</span> · bound to snapshot{' '}
                            <span className="font-mono">{batch.snapshot_fingerprint.slice(0, 19)}…</span>
                        </p>
                        <div className="mt-2 flex flex-wrap items-start gap-x-6 gap-y-2">
                            <Field className="w-full max-w-56">
                                <FieldLabel htmlFor="screening-seat">Seat label</FieldLabel>
                                <Input
                                    id="screening-seat"
                                    ref={seatRef}
                                    value={seat}
                                    disabled={busy}
                                    onChange={(event) => {
                                        seatEdited.current = true;
                                        resetSelection.current = true;
                                        setSeat(event.target.value);
                                    }}
                                />
                                <FieldDescription>A review seat, not your identity.</FieldDescription>
                            </Field>
                            <Field orientation="horizontal" className="items-start">
                                <Checkbox
                                    id="screening-adjudicator"
                                    checked={adjudicator}
                                    onCheckedChange={(checked) => toggleAdjudicator(checked)}
                                    disabled={busy || disabled}
                                />
                                <div className="flex min-w-0 flex-col gap-1">
                                    <FieldLabel htmlFor="screening-adjudicator">Adjudicator view</FieldLabel>
                                    <FieldDescription>
                                        Explicitly reveals both seat heads and enables adjudication.
                                    </FieldDescription>
                                </div>
                            </Field>
                        </div>
                    </div>

                    {failure && failure.field !== 'reason_code' && (
                        <Alert variant="destructive" className="border-destructive/30">
                            <AlertTriangle aria-hidden="true" />
                            <AlertTitle>Screening refused</AlertTitle>
                            <AlertDescription className="min-w-0 break-words">
                                {failure.message}
                                {failure.code ? ` (${failure.code})` : ''}
                            </AlertDescription>
                        </Alert>
                    )}

                    {refusals.length > 0 && (
                        <Alert variant="destructive" className="border-destructive/30">
                            <AlertTriangle aria-hidden="true" />
                            <AlertTitle>Collection refused</AlertTitle>
                            <AlertDescription>
                                <p>Resolve every study listed, then collect again.</p>
                                <ul className="mt-2 grid gap-1.5">
                                    {refusals.map((refusal) => (
                                        <li
                                            key={refusal.study_id}
                                            className="flex min-w-0 flex-wrap items-start gap-x-2 gap-y-1"
                                        >
                                            <span className="font-medium text-foreground">
                                                {titleOf(refusal.study_id)}
                                            </span>
                                            <span className="rounded border border-current/30 px-1 font-mono text-[10px]">
                                                {refusal.reason}
                                            </span>
                                            <span className="min-w-0 break-words">{refusal.message}</span>
                                            <button
                                                type="button"
                                                className="text-xs font-medium underline underline-offset-2"
                                                onClick={() => {
                                                    setView('all');
                                                    setSelectedId(refusal.study_id);
                                                }}
                                            >
                                                Open
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            </AlertDescription>
                        </Alert>
                    )}

                    <div className="flex flex-col gap-4 lg:grid lg:grid-cols-[200px_minmax(0,1fr)_330px] lg:items-start">
                        <div className="order-3 min-w-0 lg:order-1">
                            <QueueRail
                                counts={counts}
                                view={view}
                                viewLabel={viewLabel}
                                items={viewItems}
                                selectedId={selected?.id ?? null}
                                seat={seat}
                                skipped={skipped}
                                adjudicator={adjudicator}
                                onView={changeView}
                                onSelect={(studyID) => {
                                    setSelectedId(studyID);
                                    setFailure(null);
                                }}
                            />
                        </div>
                        <div className="order-1 min-w-0 lg:order-2">
                            {selected ? (
                                <RecordPane
                                    study={selected}
                                    batch={batch}
                                    adjudicator={adjudicator}
                                    seat={seat}
                                    position={position}
                                    viewLabel={viewLabel}
                                    overallDecided={overallDecided}
                                    ownDecided={ownDecided}
                                    adjudicated={adjudicated}
                                    total={total}
                                    titleRef={titleRef}
                                    onPrevious={() => move(-1)}
                                    onNext={() => move(1)}
                                />
                            ) : (
                                <HandOff
                                    headingRef={handoffRef}
                                    view={view}
                                    counts={counts}
                                    adjudicator={adjudicator}
                                    collected={!!collection}
                                    onCollect={() => setCollectOpen(true)}
                                    onAdjudicator={() => toggleAdjudicator(true)}
                                    onSeat={() => seatRef.current?.focus()}
                                    onView={changeView}
                                />
                            )}
                        </div>
                        <div className="order-2 min-w-0 lg:order-3">
                            {selected ? (
                                <DecisionColumn
                                    study={selected}
                                    seat={seat}
                                    adjudicator={adjudicator}
                                    collected={!!collection}
                                    busy={busy}
                                    disabled={disabled}
                                    draft={selectedDraft}
                                    failure={failure}
                                    parents={parents}
                                    canAdjudicate={
                                        adjudicator &&
                                        selected.disagreement === true &&
                                        parents.length === 2 &&
                                        !selected.adjudication &&
                                        !collection
                                    }
                                    reasonRef={reasonRef}
                                    onDraft={(patch) => setDraft(selected.id, patch)}
                                    onChoose={chooseOutcome}
                                    onVote={() => {
                                        if (selectedDraft.outcome) void submitVote(selected, selectedDraft.outcome);
                                    }}
                                    onAdjudicate={() => void adjudicate(selected)}
                                    onReopen={reopen}
                                />
                            ) : (
                                <section className="rounded-xl border border-border bg-card p-4 text-sm text-muted-foreground">
                                    Select a study from the queue to record a decision.
                                </section>
                            )}
                        </div>
                    </div>

                    <div
                        data-decision-bar
                        role="group"
                        aria-label="Decision"
                        className="sticky bottom-0 z-20 flex flex-wrap items-center gap-1.5 rounded-xl border border-border bg-white/95 px-2.5 py-2 backdrop-blur"
                    >
                        <span className="hidden px-1.5 text-[10px] font-semibold tracking-[0.14em] text-muted-foreground uppercase sm:inline">
                            Decide
                        </span>
                        <Button
                            size="sm"
                            className="bg-primary text-primary-foreground hover:bg-primary/90"
                            disabled={!selected || locked}
                            onClick={() => chooseFromBar('INCLUDE')}
                        >
                            <Check aria-hidden="true" /> Include <Kbd>I</Kbd>
                        </Button>
                        <Button
                            size="sm"
                            variant="outline"
                            disabled={!selected || locked}
                            onClick={() => chooseFromBar('MAYBE')}
                        >
                            Maybe <Kbd>M</Kbd>
                        </Button>
                        <Button
                            size="sm"
                            variant="outline"
                            disabled={!selected || locked}
                            onClick={() => chooseFromBar('EXCLUDE')}
                        >
                            Exclude <Kbd>E</Kbd>
                        </Button>
                        <Button size="sm" variant="ghost" disabled={!selected} onClick={skip}>
                            <SkipForward aria-hidden="true" /> Skip <Kbd>S</Kbd>
                        </Button>
                        <div className="ml-auto flex items-center gap-1.5">
                            <Button size="sm" variant="ghost" disabled={!selected?.own_head || locked} onClick={reopen}>
                                <Undo2 aria-hidden="true" /> Undo <Kbd>Z</Kbd>
                            </Button>
                            <Button
                                size="sm"
                                variant="secondary"
                                disabled={viewItems.length === 0}
                                onClick={() => move(1)}
                            >
                                Next <Kbd>N</Kbd>
                            </Button>
                        </div>
                    </div>

                    {!collection && (
                        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card px-4 py-3">
                            <div>
                                <Eyebrow>Collect</Eyebrow>
                                <p className="mt-0.5 text-sm text-muted-foreground">
                                    Seal one final outcome per study. The server refuses until every study is resolved.
                                </p>
                            </div>
                            <Button disabled={busy || disabled} onClick={() => setCollectOpen(true)}>
                                {busy && <Spinner />}
                                Collect screening
                            </Button>
                        </div>
                    )}

                    {collection && <CollectionSummary collection={collection} titleOf={titleOf} />}
                </>
            )}

            <Modal open={helpOpen} onClose={() => setHelpOpen(false)} labelledBy="screening-shortcuts-title">
                <h2 id="screening-shortcuts-title" className="font-serif text-2xl">
                    Keyboard shortcuts
                </h2>
                <table className="mt-3 w-full text-sm">
                    <tbody>
                        {[
                            ['I', 'Include the current study'],
                            ['M', 'Maybe the current study'],
                            ['E', 'Exclude: opens the reason field'],
                            ['S', 'Skip: moves on and writes nothing'],
                            ['N / J', 'Next study'],
                            ['K', 'Previous study'],
                            ['Z', 'Undo / change my decision'],
                            ['Enter', 'Confirm the reason when the exclude field is focused'],
                            ['?', 'Open this help'],
                            ['Esc', 'Close this help'],
                        ].map(([keys, action]) => (
                            <tr key={keys}>
                                <th scope="row" className="w-20 py-1 text-left font-mono text-xs">
                                    {keys}
                                </th>
                                <td className="py-1 text-muted-foreground">{action}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                <p className="mt-3 text-xs text-muted-foreground">
                    Shortcuts are off while typing in a field. Skip never records an event.
                </p>
                <div className="mt-4 flex justify-end">
                    <Button onClick={() => setHelpOpen(false)}>Close</Button>
                </div>
            </Modal>

            <CollectDialog
                open={collectOpen}
                onClose={() => setCollectOpen(false)}
                onConfirm={() => void collect()}
                busy={busy}
                studies={studies}
                counts={counts}
                adjudicator={adjudicator}
                ownDecided={ownDecided}
                adjudicated={adjudicated}
            />
        </section>
    );
}

function HandOff({
    headingRef,
    view,
    counts,
    adjudicator,
    collected,
    onCollect,
    onAdjudicator,
    onSeat,
    onView,
}: {
    headingRef: RefObject<HTMLHeadingElement | null>;
    view: QueueView;
    counts: BatchCounts;
    adjudicator: boolean;
    collected: boolean;
    onCollect: () => void;
    onAdjudicator: () => void;
    onSeat: () => void;
    onView: (view: QueueView) => void;
}) {
    let heading = 'This view is empty';
    let body = 'Switch views or seat to find the next study.';
    if (view === 'need') {
        if (counts.total === 0) {
            heading = 'No studies in this batch';
            body =
                'The batch is bound to an empty corpus snapshot. Collect it to seal zero finals, or accept records in Corpus first.';
        } else if (counts.need === 0) {
            heading = 'Your queue is clear';
            body = 'Every study has a head for this seat.';
            if (counts.conflicts > 0)
                body += ` Resolve ${counts.conflicts} seat conflict${counts.conflicts === 1 ? '' : 's'} before collecting.`;
            if (counts.disagreements > 0)
                body += ` Adjudicate ${counts.disagreements} seat disagreement${counts.disagreements === 1 ? '' : 's'}.`;
            if (counts.conflicts === 0 && counts.disagreements === 0) {
                body += collected
                    ? ' The screening is collected; the sealed finals are below.'
                    : ' Collect the screening to seal the finals, or switch seat to screen blind again.';
            }
        }
    } else if (view === 'conflicts') {
        heading = counts.conflicts === 0 ? 'No seat conflicts' : 'Conflicts need review';
        body =
            counts.conflicts === 0
                ? 'No seat has disagreeing current heads.'
                : 'Open a conflicted study and supersede one of your heads with a single outcome.';
    } else if (view === 'disagreements') {
        heading = adjudicator ? 'No disagreements' : 'Reveal both seats first';
        body = adjudicator
            ? 'The two seats currently agree, or every disagreement is adjudicated.'
            : 'The adjudicator view reveals both seats’ heads before they can be compared.';
    } else if (view === 'decided') {
        heading = 'Nothing decided yet';
        body = 'Record a vote for this seat and it will appear here.';
    } else if (counts.total === 0) {
        heading = 'No studies in this batch';
        body = 'The batch is bound to an empty corpus snapshot.';
    }
    return (
        <section className="rounded-xl border border-border bg-card p-5">
            <Eyebrow>Hand-off</Eyebrow>
            <h3 ref={headingRef} tabIndex={-1} className="mt-1 font-serif text-3xl focus:outline-none">
                {heading}
            </h3>
            <p className="mt-2 max-w-prose text-sm text-muted-foreground">{body}</p>
            <div className="mt-4 flex flex-wrap gap-2">
                {!collected && <Button onClick={onCollect}>Collect screening</Button>}
                {!adjudicator && (
                    <Button variant="outline" onClick={onAdjudicator}>
                        Open adjudicator view
                    </Button>
                )}
                <Button variant="ghost" onClick={onSeat}>
                    Switch seat
                </Button>
                {view !== 'need' && (
                    <Button variant="outline" onClick={() => onView('need')}>
                        Back to need you
                    </Button>
                )}
            </div>
        </section>
    );
}

function CollectionSummary({
    collection,
    titleOf,
}: {
    collection: ScreeningCollection;
    titleOf: (studyID: string) => string;
}) {
    const sources = collection.finals.reduce<Record<string, number>>((acc, final) => {
        acc[final.source] = (acc[final.source] ?? 0) + 1;
        return acc;
    }, {});
    return (
        <section className="rounded-xl border border-border bg-card p-4">
            <div className="flex flex-wrap items-center gap-2">
                <h3 className="font-serif text-2xl">Screening collected</h3>
                <span className="rounded-full border border-emerald-300 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-900">
                    ✓ Collected
                </span>
            </div>
            <p className="mt-1 text-xs break-all text-muted-foreground">
                Digest <span className="font-mono">{collection.data_digest}</span> · sealed by {collection.created_by} ·{' '}
                {formatWhen(collection.created_at)}
            </p>
            <div className="mt-2 flex flex-wrap gap-1.5">
                {Object.entries(sources).map(([source, value]) => (
                    <span key={source} className="rounded-md border border-border px-2 py-0.5 text-[11px]">
                        {source} <span className="font-mono">{value}</span>
                    </span>
                ))}
            </div>
            <ul className="mt-3 grid gap-1">
                {collection.finals.map((final) => (
                    <li key={final.study_id} className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                        <OutcomeBadge outcome={final.outcome} />
                        <span className="min-w-0 font-medium break-words">{titleOf(final.study_id)}</span>
                        <span className="text-muted-foreground">{final.source}</span>
                        <span className="min-w-0 font-mono text-[10px] break-all text-muted-foreground">
                            parents {final.parent_event_ids.join(', ') || '–'}
                        </span>
                    </li>
                ))}
            </ul>
        </section>
    );
}

function Modal({
    open,
    onClose,
    labelledBy,
    children,
}: {
    open: boolean;
    onClose: () => void;
    labelledBy: string;
    children: ReactNode;
}) {
    const panel = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!open) return;
        const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        const timer = window.setTimeout(() => {
            panel.current?.querySelector<HTMLElement>('button, input, select, textarea, [href]')?.focus();
        }, 0);
        return () => {
            window.clearTimeout(timer);
            previous?.focus();
        };
    }, [open]);
    if (!open) return null;
    return (
        <div
            className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-zinc-900/40 p-4 pt-[8vh]"
            onMouseDown={(event) => {
                if (event.target === event.currentTarget) onClose();
            }}
        >
            <div
                ref={panel}
                role="dialog"
                aria-modal="true"
                aria-labelledby={labelledBy}
                className="w-full max-w-lg rounded-xl border border-border bg-white p-5"
            >
                {children}
            </div>
        </div>
    );
}

type Projection = { single: number; consensus: number; adjudication: number; unresolved: number };

function projectFinals(studies: ScreeningStudy[]): Projection {
    const projection: Projection = { single: 0, consensus: 0, adjudication: 0, unresolved: 0 };
    for (const study of studies) {
        if (study.adjudication) {
            projection.adjudication += 1;
            continue;
        }
        if (study.conflict) {
            projection.unresolved += 1;
            continue;
        }
        const heads = parentHeads(study);
        if (heads.length === 0 || new Set(heads.map((head) => head.outcome)).size > 1) {
            projection.unresolved += 1;
            continue;
        }
        if (heads.length >= 2) projection.consensus += 1;
        else projection.single += 1;
    }
    return projection;
}

function CollectDialog({
    open,
    onClose,
    onConfirm,
    busy,
    studies,
    counts,
    adjudicator,
    ownDecided,
    adjudicated,
}: {
    open: boolean;
    onClose: () => void;
    onConfirm: () => void;
    busy: boolean;
    studies: ScreeningStudy[];
    counts: BatchCounts;
    adjudicator: boolean;
    ownDecided: number;
    adjudicated: number;
}) {
    const projection = projectFinals(studies);
    return (
        <Modal open={open} onClose={onClose} labelledBy="screening-collect-title">
            <h2 id="screening-collect-title" className="font-serif text-2xl">
                Collect screening?
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
                Sealing writes one final outcome per study and cannot be undone.
            </p>
            <dl className="mt-3 grid grid-cols-2 gap-2 text-sm">
                <div className="rounded-md border border-border px-2 py-1.5">
                    <dt className="text-[11px] text-muted-foreground">Studies</dt>
                    <dd className="font-mono text-lg">{counts.total}</dd>
                </div>
                <div className="rounded-md border border-border px-2 py-1.5">
                    <dt className="text-[11px] text-muted-foreground">Your head:</dt>
                    <dd className="font-mono text-lg">{ownDecided}</dd>
                </div>
                <div className="rounded-md border border-border px-2 py-1.5">
                    <dt className="text-[11px] text-muted-foreground">Adjudicated:</dt>
                    <dd className="font-mono text-lg">{adjudicated}</dd>
                </div>
                <div className="rounded-md border border-border px-2 py-1.5">
                    <dt className="text-[11px] text-muted-foreground">Need you</dt>
                    <dd className="font-mono text-lg">{counts.need}</dd>
                </div>
            </dl>
            {adjudicator ? (
                <p className="mt-2 text-xs text-muted-foreground">
                    Expected source mix: single <span className="font-mono">{projection.single}</span> · consensus{' '}
                    <span className="font-mono">{projection.consensus}</span> · adjudication{' '}
                    <span className="font-mono">{projection.adjudication}</span> · unresolved{' '}
                    <span className="font-mono">{projection.unresolved}</span>
                </p>
            ) : (
                <p className="mt-2 text-xs text-muted-foreground">
                    Turn on the adjudicator view to preview the final source mix. Conflicts appear as{' '}
                    <span className="font-mono">{counts.conflicts}</span>.
                </p>
            )}
            {(counts.need > 0 || counts.conflicts > 0 || (adjudicator && projection.unresolved > 0)) && (
                <p className="mt-2 rounded-md border border-amber-300 bg-amber-50 px-2 py-1.5 text-xs text-amber-900">
                    The server may refuse collection until every study is resolved. A refusal lists the exact per-study
                    reasons.
                </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
                <Button variant="ghost" onClick={onClose}>
                    Cancel
                </Button>
                <Button disabled={busy} onClick={onConfirm}>
                    {busy && <Spinner />}
                    Seal screening
                </Button>
            </div>
        </Modal>
    );
}
