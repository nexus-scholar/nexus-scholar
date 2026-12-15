import type { RefObject } from 'react';
import { ArrowLeft, ArrowRight, ChevronDown } from 'lucide-react';

import { Button } from '@/components/ui/button';

import type { ScreeningBatch, ScreeningEvent, ScreeningStudy } from '../api';
import { Eyebrow, HeadLine, OutcomeBadge, formatWhen, hasAbstract, studyTitle } from './parts';

type Props = {
    study: ScreeningStudy;
    batch: ScreeningBatch;
    adjudicator: boolean;
    seat: string;
    position: { index: number; total: number } | null;
    viewLabel: string;
    overallDecided: number;
    ownDecided: number;
    adjudicated: number;
    total: number;
    titleRef: RefObject<HTMLHeadingElement | null>;
    onPrevious: () => void;
    onNext: () => void;
};

export default function RecordPane({
    study,
    batch,
    adjudicator,
    seat,
    position,
    viewLabel,
    overallDecided,
    ownDecided,
    adjudicated,
    total,
    titleRef,
    onPrevious,
    onNext,
}: Props) {
    const events = study.events ?? [];
    const percent = total > 0 ? Math.round((overallDecided / total) * 100) : 0;
    return (
        <div className="flex min-w-0 flex-col gap-3">
            <section aria-label="Position and progress" className="rounded-xl border border-border bg-card px-4 py-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-sm font-medium">
                        {position ? `Study ${position.index + 1} of ${position.total}` : 'Selected study'}
                    </p>
                    <div className="flex items-center gap-1">
                        <Button variant="ghost" size="icon-sm" aria-label="Previous study" onClick={onPrevious}>
                            <ArrowLeft aria-hidden="true" />
                        </Button>
                        <Button variant="ghost" size="icon-sm" aria-label="Next study" onClick={onNext}>
                            <ArrowRight aria-hidden="true" />
                        </Button>
                    </div>
                </div>
                <p className="mt-0.5 text-[11px] tracking-wide text-muted-foreground uppercase">{viewLabel} view</p>
                <div
                    role="img"
                    aria-label={`${overallDecided} of ${total} studies decided`}
                    className="mt-2 h-1.5 overflow-hidden rounded-full bg-muted"
                >
                    <div
                        className="h-full rounded-full bg-primary transition-[width]"
                        style={{ width: `${percent}%` }}
                    />
                </div>
                <div className="mt-3 grid gap-1.5 text-[11px]">
                    <ProgressRow label="Your head:" value={ownDecided} total={total} tone="bg-primary" />
                    <ProgressRow label="Adjudicated:" value={adjudicated} total={total} tone="bg-amber-500" />
                </div>
            </section>

            <article
                aria-labelledby="screening-record-title"
                className="min-w-0 rounded-xl border border-border bg-card"
            >
                <div className="flex flex-col gap-1 px-4 pt-4">
                    <div className="flex flex-wrap items-center gap-2">
                        <Eyebrow>Record</Eyebrow>
                        {study.conflict && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-red-400 bg-red-50 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-red-800 uppercase">
                                Seat conflict
                            </span>
                        )}
                        {adjudicator && study.disagreement && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-amber-400 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-amber-900 uppercase">
                                Seats disagree
                            </span>
                        )}
                        {!hasAbstract(study) && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-border bg-muted px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-muted-foreground uppercase">
                                Title only
                            </span>
                        )}
                    </div>
                    <h3
                        id="screening-record-title"
                        ref={titleRef}
                        tabIndex={-1}
                        className="font-serif text-3xl leading-tight text-foreground focus:outline-none"
                    >
                        {studyTitle(study)}
                    </h3>
                    <p className="text-xs text-muted-foreground">
                        {[study.authors.join('; '), study.year ? String(study.year) : ''].filter(Boolean).join(' · ')}
                    </p>
                </div>
                <div className="px-4 py-3">
                    {hasAbstract(study) ? (
                        <p className="text-sm leading-relaxed text-foreground">{study.abstract}</p>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            No abstract in the corpus record. Decide on the title and metadata.
                        </p>
                    )}
                </div>
                <div className="flex flex-wrap items-center gap-2 border-t border-border px-4 py-2">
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
                    {!study.own_head && !study.adjudication && (
                        <span className="text-xs text-muted-foreground">No head for this seat yet.</span>
                    )}
                </div>

                <details className="group border-t border-border px-4 py-2">
                    <summary className="flex cursor-pointer list-none items-center gap-2 text-xs font-medium text-muted-foreground select-none [&::-webkit-details-marker]:hidden">
                        Record details and event history
                        <ChevronDown
                            aria-hidden="true"
                            className="ml-auto size-3.5 shrink-0 transition-transform group-open:rotate-180"
                        />
                    </summary>
                    <div className="mt-2 grid gap-3 pb-2">
                        <dl className="grid gap-1.5 text-[11px]">
                            <DetailRow label="Batch id" value={batch.id} />
                            <DetailRow label="Batch SHA-256" value={batch.batch_sha256} />
                            <DetailRow label="Snapshot id" value={batch.snapshot_id} />
                            <DetailRow label="Snapshot fingerprint" value={batch.snapshot_fingerprint} />
                            <DetailRow label="Study id" value={study.id} />
                            <DetailRow label="Seat view" value={seat.trim() || '(none)'} />
                        </dl>
                        <div>
                            <p className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
                                {adjudicator ? 'Event history' : 'Your events on this study'}
                            </p>
                            {events.length === 0 ? (
                                <p className="mt-1 text-xs text-muted-foreground">No events visible in this view.</p>
                            ) : (
                                <ol className="mt-1 grid gap-2">
                                    {events.map((event) => (
                                        <EventCard key={event.id} event={event} />
                                    ))}
                                </ol>
                            )}
                        </div>
                    </div>
                </details>
            </article>
        </div>
    );
}

function ProgressRow({ label, value, total, tone }: { label: string; value: number; total: number; tone: string }) {
    const percent = total > 0 ? Math.round((value / total) * 100) : 0;
    return (
        <div className="flex items-center gap-2">
            <span className="w-24 shrink-0 text-muted-foreground">{label}</span>
            <span className="h-1 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                <span className={`block h-full rounded-full ${tone}`} style={{ width: `${percent}%` }} />
            </span>
            <span className="w-10 shrink-0 text-right font-mono text-[10px] tabular-nums">
                {value}/{total}
            </span>
        </div>
    );
}

export function DetailRow({ label, value }: { label: string; value?: string | null }) {
    return (
        <div className="grid min-w-0 gap-0.5">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="font-mono break-all text-foreground/90">{value || '–'}</dd>
        </div>
    );
}

function EventCard({ event }: { event: ScreeningEvent }) {
    return (
        <li className="min-w-0 rounded-md border border-border bg-muted/30 p-2">
            <div className="flex flex-wrap items-center gap-1.5">
                <OutcomeBadge outcome={event.outcome} />
                <span className="text-[10px] font-semibold tracking-wide text-muted-foreground uppercase">
                    {event.kind}
                </span>
                <span className="text-[10px] text-muted-foreground">
                    {event.seat} · {event.actor}
                </span>
            </div>
            {event.reason_code && (
                <p className="mt-1 text-[11px]">
                    Reason <span className="font-mono">{event.reason_code}</span>
                </p>
            )}
            {event.note && <p className="mt-0.5 text-[11px] text-muted-foreground">{event.note}</p>}
            <dl className="mt-1 grid gap-0.5 text-[10px]">
                <DetailRow label="Event" value={event.id} />
                {event.supersedes_id && <DetailRow label="Supersedes" value={event.supersedes_id} />}
                {event.parent_ids && event.parent_ids.length > 0 && (
                    <DetailRow label="Parents" value={event.parent_ids.join(', ')} />
                )}
                <DetailRow label="Time" value={formatWhen(event.decided_at)} />
            </dl>
        </li>
    );
}
