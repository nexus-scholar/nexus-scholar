import { Inbox } from 'lucide-react';

import type { ScreeningStudy } from '../api';
import {
    OutcomeBadge,
    queueViews,
    studyFacts,
    studyTitle,
    hasAbstract,
    viewCount,
    type BatchCounts,
    type QueueView,
} from './parts';

type Props = {
    counts: BatchCounts;
    view: QueueView;
    viewLabel: string;
    items: ScreeningStudy[];
    selectedId: string | null;
    seat: string;
    skipped: Set<string>;
    adjudicator: boolean;
    onView: (view: QueueView) => void;
    onSelect: (studyId: string) => void;
};

export default function QueueRail({
    counts,
    view,
    viewLabel,
    items,
    selectedId,
    seat,
    skipped,
    adjudicator,
    onView,
    onSelect,
}: Props) {
    const stats: { label: string; value: number }[] = [
        { label: 'Need you', value: counts.need },
        { label: 'Decided', value: counts.decided },
        { label: 'Conflicts', value: counts.conflicts },
        { label: 'Disagreements', value: counts.disagreements },
        { label: 'Adjudicated', value: counts.adjudicated },
    ];

    return (
        <nav
            aria-label="Screening queue"
            className="flex min-w-0 flex-col gap-3 rounded-xl border border-border bg-card p-3"
        >
            <div>
                <p className="text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase">Your seat</p>
                <p className="mt-0.5 truncate text-sm font-medium">{seat.trim() || 'No seat label'}</p>
                <dl className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1.5 lg:grid-cols-1">
                    {stats.map((stat) => (
                        <div key={stat.label} className="flex items-baseline justify-between gap-2">
                            <dt className="text-[11px] text-muted-foreground">{stat.label}</dt>
                            <dd className="font-mono text-base leading-none tabular-nums">{stat.value}</dd>
                        </div>
                    ))}
                </dl>
            </div>

            <div>
                <p className="text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase">Views</p>
                <div role="group" aria-label="Queue view" className="mt-1.5 flex flex-wrap gap-1 lg:flex-col">
                    {queueViews.map((entry) => (
                        <button
                            key={entry.key}
                            type="button"
                            aria-pressed={view === entry.key}
                            onClick={() => onView(entry.key)}
                            className={`flex min-h-8 items-center justify-between gap-2 rounded-md px-2 py-1 text-left text-xs font-medium transition-colors ${
                                view === entry.key
                                    ? 'bg-primary text-primary-foreground'
                                    : 'text-foreground hover:bg-muted'
                            }`}
                        >
                            <span>{entry.label}</span>
                            <span
                                className={`font-mono text-[10px] tabular-nums ${
                                    view === entry.key ? 'text-primary-foreground/80' : 'text-muted-foreground'
                                }`}
                            >
                                {viewCount(counts, entry.key)}
                            </span>
                        </button>
                    ))}
                </div>
            </div>

            <div className="min-w-0">
                <p className="flex items-baseline justify-between gap-2">
                    <span className="text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase">
                        {viewLabel}
                    </span>
                    <span className="font-mono text-[10px] text-muted-foreground tabular-nums">{items.length}</span>
                </p>
                {items.length === 0 ? (
                    <p className="mt-2 flex items-center gap-1.5 text-xs text-muted-foreground">
                        <Inbox aria-hidden="true" className="size-3.5" />
                        Nothing in this view.
                    </p>
                ) : (
                    <ol className="mt-1.5 grid max-h-[46vh] gap-0.5 overflow-y-auto pr-0.5">
                        {items.map((study) => {
                            const current = study.id === selectedId;
                            return (
                                <li key={study.id}>
                                    <button
                                        type="button"
                                        aria-current={current ? 'true' : undefined}
                                        onClick={() => onSelect(study.id)}
                                        className={`w-full rounded-md border-l-2 px-2 py-1.5 text-left transition-colors ${
                                            current
                                                ? 'border-primary bg-primary/5'
                                                : 'border-transparent hover:bg-muted/60'
                                        }`}
                                    >
                                        <span className="line-clamp-2 text-xs leading-snug">{studyTitle(study)}</span>
                                        <span className="mt-0.5 flex flex-wrap items-center gap-x-1 gap-y-0.5 text-[10px] text-muted-foreground">
                                            <QueueStatus study={study} adjudicator={adjudicator} />
                                            {skipped.has(study.id) ? <span>· skipped</span> : null}
                                        </span>
                                    </button>
                                </li>
                            );
                        })}
                    </ol>
                )}
                {skipped.size > 0 && (
                    <p className="mt-2 text-[10px] text-muted-foreground">
                        {skipped.size} skipped this session · nothing was recorded
                    </p>
                )}
            </div>
        </nav>
    );
}

function QueueStatus({ study, adjudicator }: { study: ScreeningStudy; adjudicator: boolean }) {
    const facts = studyFacts(study);
    return (
        <>
            {facts.ownHead ? (
                <span className="inline-flex items-center gap-1">
                    <span>You</span>
                    <OutcomeBadge outcome={facts.ownHead.outcome} />
                </span>
            ) : !facts.adjudication ? (
                <span>Undecided</span>
            ) : null}
            {facts.adjudication ? (
                <span className="inline-flex items-center gap-1">
                    <span>Adj</span>
                    <OutcomeBadge outcome={facts.adjudication.outcome} />
                </span>
            ) : null}
            {facts.conflict ? <span className="font-semibold text-red-700">conflict</span> : null}
            {adjudicator && facts.disagreement ? (
                <span className="font-semibold text-amber-700">seats disagree</span>
            ) : null}
            {!hasAbstract(study) ? <span>· title only</span> : null}
        </>
    );
}
