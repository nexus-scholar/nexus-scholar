import type { RefObject } from 'react';

import { Button } from '@/components/ui/button';
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';
import { Textarea } from '@/components/ui/textarea';

import type { ScreeningEvent, ScreeningStudy } from '../api';
import {
    HeadLine,
    OutcomeBadge,
    formatWhen,
    headsBySeat,
    headsForSeat,
    outcomeTone,
    reasonProblem,
    type Draft,
    type Outcome,
} from './parts';

export type Failure = { message: string; field?: string; code?: string };

type Props = {
    study: ScreeningStudy;
    seat: string;
    adjudicator: boolean;
    collected: boolean;
    busy: boolean;
    disabled: boolean;
    draft: Draft;
    failure: Failure | null;
    parents: ScreeningEvent[];
    canAdjudicate: boolean;
    reasonRef: RefObject<HTMLInputElement | null>;
    onDraft: (patch: Partial<Draft>) => void;
    onChoose: (outcome: Outcome) => void;
    onVote: () => void;
    onAdjudicate: () => void;
    onReopen: () => void;
};

const outcomes: Outcome[] = ['INCLUDE', 'MAYBE', 'EXCLUDE'];

export default function DecisionColumn({
    study,
    seat,
    adjudicator,
    collected,
    busy,
    disabled,
    draft,
    failure,
    parents,
    canAdjudicate,
    reasonRef,
    onDraft,
    onChoose,
    onVote,
    onAdjudicate,
    onReopen,
}: Props) {
    const myHeads = headsForSeat(study.heads, seat);
    const showEditor = !study.own_head || draft.editing || adjudicator;
    const showChips = adjudicator || draft.editing || draft.outcome !== null || failure !== null;
    const inlineReason = draft.reason.trim() ? reasonProblem(draft.reason) : '';
    const serverReason = failure?.field === 'reason_code' ? failure.message : '';
    const reasonInvalid = !!(inlineReason || serverReason);
    const locked = busy || disabled || collected;

    return (
        <aside data-decision-column className="flex min-w-0 flex-col gap-3">
            <section
                aria-labelledby="screening-decision-heading"
                className="rounded-xl border border-border bg-card p-3"
            >
                <div className="flex items-center justify-between gap-2">
                    <p
                        id="screening-decision-heading"
                        className="text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase"
                    >
                        Decision
                    </p>
                    <span className="max-w-40 truncate text-[11px] text-muted-foreground">
                        {seat.trim() || 'No seat label'}
                    </span>
                </div>

                {(study.own_head || study.adjudication) && (
                    <div className="mt-2 flex flex-wrap items-center gap-2">
                        {study.own_head && (
                            <HeadLine
                                label="Your head:"
                                outcome={study.own_head.outcome}
                                reason={study.own_head.reason_code}
                            />
                        )}
                        {study.adjudication && (
                            <HeadLine
                                label="Adjudicated:"
                                outcome={study.adjudication.outcome}
                                reason={study.adjudication.reason_code}
                            />
                        )}
                        {study.conflict && (
                            <span className="text-[11px] font-semibold text-red-700">
                                Conflicting heads for this seat
                            </span>
                        )}
                    </div>
                )}

                {!showEditor ? (
                    <div className="mt-3 flex flex-wrap items-center gap-2">
                        <Button size="sm" variant="outline" onClick={onReopen} disabled={locked}>
                            Change my decision
                        </Button>
                        <span className="text-[11px] text-muted-foreground">
                            Supersedes your current head; both events stay in the history.
                        </span>
                    </div>
                ) : (
                    <div className="mt-3 grid gap-3">
                        {showChips && (
                            <div role="group" aria-label="Outcome" className="grid grid-cols-3 gap-1.5">
                                {outcomes.map((outcome) => (
                                    <button
                                        key={outcome}
                                        type="button"
                                        aria-pressed={draft.outcome === outcome}
                                        onClick={() => onChoose(outcome)}
                                        className={`flex min-h-9 items-center justify-center rounded-md border px-1 text-[11px] font-semibold transition-colors ${
                                            draft.outcome === outcome
                                                ? outcomeTone(outcome)
                                                : 'border-border bg-background text-muted-foreground hover:bg-muted'
                                        }`}
                                    >
                                        {outcome}
                                    </button>
                                ))}
                            </div>
                        )}

                        {draft.outcome === 'EXCLUDE' && (
                            <div data-exclude-form className="rounded-lg border border-zinc-300 bg-zinc-50/80 p-2.5">
                                <Field data-invalid={reasonInvalid || undefined}>
                                    <FieldLabel htmlFor="screening-reason">Reason code</FieldLabel>
                                    <Input
                                        id="screening-reason"
                                        ref={reasonRef}
                                        value={draft.reason}
                                        maxLength={64}
                                        autoComplete="off"
                                        aria-invalid={reasonInvalid || undefined}
                                        onChange={(event) => onDraft({ reason: event.target.value })}
                                        placeholder="e.g. wrong-population"
                                    />
                                    <FieldDescription>
                                        Required to exclude. Letters, digits, hyphens or underscores; start with a
                                        letter or digit.
                                    </FieldDescription>
                                    {(inlineReason || serverReason) && (
                                        <FieldError>{serverReason || inlineReason}</FieldError>
                                    )}
                                </Field>
                                <p className="mt-1 text-[11px] text-muted-foreground">
                                    Press Enter in the field to record the exclusion.
                                </p>
                            </div>
                        )}

                        <Field>
                            <FieldLabel htmlFor="screening-note">Note (optional)</FieldLabel>
                            <Textarea
                                id="screening-note"
                                rows={2}
                                maxLength={1000}
                                value={draft.note}
                                onChange={(event) => onDraft({ note: event.target.value })}
                                placeholder="Context for this decision…"
                            />
                        </Field>

                        {myHeads.length > 1 && (
                            <fieldset className="grid gap-1 rounded-md border border-red-300 p-2">
                                <legend className="px-1 text-[11px] font-semibold text-red-800">
                                    Supersede which head?
                                </legend>
                                {myHeads.map((head) => (
                                    <label key={head.id} className="flex items-start gap-1.5 text-[11px]">
                                        <input
                                            type="radio"
                                            name={`supersede-${study.id}`}
                                            className="mt-0.5"
                                            checked={(draft.supersedeId || study.own_head?.id) === head.id}
                                            onChange={() => onDraft({ supersedeId: head.id })}
                                        />
                                        <span className="min-w-0">
                                            <OutcomeBadge outcome={head.outcome} />{' '}
                                            <span className="font-mono break-all">{head.id}</span>
                                        </span>
                                    </label>
                                ))}
                            </fieldset>
                        )}

                        <div className="flex flex-wrap items-center gap-2">
                            <Button size="sm" disabled={!draft.outcome || locked || !seat.trim()} onClick={onVote}>
                                {busy && <Spinner />}
                                {draft.outcome
                                    ? study.own_head
                                        ? `Reopen as ${draft.outcome}`
                                        : `Record vote ${draft.outcome}`
                                    : 'Record vote'}
                            </Button>
                            {!seat.trim() && <span className="text-[11px] text-red-700">Seat label required.</span>}
                        </div>

                        {failure && failure.field !== 'reason_code' && (
                            <p
                                role="alert"
                                className="min-w-0 rounded-md border border-red-300 bg-red-50 px-2 py-1.5 text-[11px] break-words text-red-900"
                            >
                                {failure.message}
                                {failure.code ? ` (${failure.code})` : ''}
                            </p>
                        )}
                    </div>
                )}
            </section>

            {adjudicator && (
                <section
                    aria-labelledby="screening-adjudication-heading"
                    className="rounded-xl border border-border bg-card p-3"
                >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <p
                            id="screening-adjudication-heading"
                            className="text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase"
                        >
                            Adjudicator view
                        </p>
                        {study.disagreement && (
                            <span className="rounded-md border border-amber-400 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-amber-900 uppercase">
                                Seats disagree
                            </span>
                        )}
                    </div>
                    <p className="mt-1 text-[11px] text-muted-foreground">
                        A reveal mode, not an identity. Both seat heads are shown for comparison.
                    </p>

                    {(study.heads?.length ?? 0) === 0 ? (
                        <p className="mt-2 text-xs text-muted-foreground">No seat heads recorded yet.</p>
                    ) : (
                        <div
                            data-adjudication
                            className={`mt-2 rounded-lg border p-2 ${
                                study.conflict ? 'border-red-500 ring-2 ring-red-500/20' : 'border-border'
                            }`}
                        >
                            {study.conflict && (
                                <p className="mb-1.5 text-[10px] font-semibold tracking-wide text-red-800 uppercase">
                                    Seat conflict · a seat has disagreeing heads
                                </p>
                            )}
                            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                                {headsBySeat(study.heads).map(([seatName, seatHeads]) => (
                                    <div key={seatName} className="min-w-0">
                                        <p className="truncate text-[10px] font-semibold tracking-wide text-muted-foreground uppercase">
                                            {seatName}
                                        </p>
                                        <div className="mt-1 grid gap-1.5">
                                            {seatHeads.map((head) => (
                                                <HeadCard
                                                    key={head.id}
                                                    head={head}
                                                    highlight={study.disagreement === true}
                                                />
                                            ))}
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}

                    {study.adjudication && (
                        <div className="mt-2 rounded-md border border-border bg-muted/30 p-2">
                            <HeadLine
                                label="Adjudicated:"
                                outcome={study.adjudication.outcome}
                                reason={study.adjudication.reason_code}
                            />
                            <p className="mt-1 text-[10px] text-muted-foreground">
                                Parents{' '}
                                <span className="font-mono break-all">
                                    {(study.adjudication.parent_ids ?? []).join(' · ') || '–'}
                                </span>
                            </p>
                        </div>
                    )}

                    {canAdjudicate ? (
                        <div className="mt-2 grid gap-1.5">
                            <Button size="sm" disabled={!draft.outcome || locked} onClick={onAdjudicate}>
                                {busy && <Spinner />}
                                {draft.outcome ? `Adjudicate as ${draft.outcome}` : 'Adjudicate'}
                            </Button>
                            <p className="text-[10px] leading-relaxed text-muted-foreground">
                                Names both parents: <span className="font-mono break-all">{parents[0]?.id ?? '–'}</span>
                                {' · '}
                                <span className="font-mono break-all">{parents[1]?.id ?? '–'}</span>
                            </p>
                        </div>
                    ) : (
                        <p className="mt-2 text-[11px] text-muted-foreground">
                            {study.adjudication
                                ? 'This study is already adjudicated.'
                                : 'Adjudication needs two seat heads with different outcomes.'}
                        </p>
                    )}
                </section>
            )}
        </aside>
    );
}

function HeadCard({ head, highlight }: { head: ScreeningEvent; highlight: boolean }) {
    return (
        <div
            className={`min-w-0 rounded-md border p-1.5 ${
                highlight ? 'border-amber-400 bg-amber-50/40' : 'border-border'
            }`}
        >
            <p className="text-xs font-semibold">
                {head.seat}: {head.outcome}
            </p>
            {head.reason_code && (
                <p className="mt-0.5 text-[10px]">
                    Reason <span className="font-mono break-all">{head.reason_code}</span>
                </p>
            )}
            {head.note && <p className="mt-0.5 text-[10px] text-muted-foreground">{head.note}</p>}
            <dl className="mt-0.5 grid gap-0.5 text-[10px] text-muted-foreground">
                <div className="flex min-w-0 flex-wrap gap-x-1">
                    <dt>Event</dt>
                    <dd className="min-w-0 font-mono break-all">{head.id}</dd>
                </div>
                <div className="flex min-w-0 flex-wrap gap-x-1">
                    <dt>Time</dt>
                    <dd>{formatWhen(head.decided_at)}</dd>
                </div>
                <div className="flex min-w-0 flex-wrap gap-x-1">
                    <dt>Actor</dt>
                    <dd className="min-w-0 break-all">{head.actor}</dd>
                </div>
            </dl>
        </div>
    );
}
