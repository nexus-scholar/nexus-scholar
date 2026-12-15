import type { ReactNode } from 'react';
import { Check, HelpCircle, X } from 'lucide-react';

import type { ScreeningEvent, ScreeningStudy } from '../api';

export type Outcome = 'INCLUDE' | 'MAYBE' | 'EXCLUDE';

export type Draft = {
    outcome: Outcome | null;
    reason: string;
    note: string;
    editing: boolean;
    supersedeId: string;
};

export const emptyDraft: Draft = { outcome: null, reason: '', note: '', editing: false, supersedeId: '' };

export type QueueView = 'need' | 'conflicts' | 'disagreements' | 'decided' | 'all';

export const queueViews: { key: QueueView; label: string }[] = [
    { key: 'need', label: 'Need you' },
    { key: 'conflicts', label: 'Conflicts' },
    { key: 'disagreements', label: 'Disagreements' },
    { key: 'decided', label: 'Decided' },
    { key: 'all', label: 'All' },
];

export type BatchCounts = {
    need: number;
    decided: number;
    conflicts: number;
    disagreements: number;
    adjudicated: number;
    total: number;
};

export type StudyFacts = {
    ownHead: ScreeningEvent | null;
    adjudication: ScreeningEvent | null;
    conflict: boolean;
    disagreement: boolean;
    decided: boolean;
    needsYou: boolean;
};

export function asOutcome(value?: string | null): Outcome | null {
    return value === 'INCLUDE' || value === 'MAYBE' || value === 'EXCLUDE' ? value : null;
}

export function studyTitle(study: ScreeningStudy): string {
    return study.title?.trim() ? study.title : '(no title)';
}

export function hasAbstract(study: ScreeningStudy): boolean {
    return !!study.abstract?.trim();
}

export function studyFacts(study: ScreeningStudy): StudyFacts {
    const ownHead = study.own_head ?? null;
    const adjudication = study.adjudication ?? null;
    const decided = ownHead !== null || adjudication !== null;
    return {
        ownHead,
        adjudication,
        conflict: study.conflict === true,
        disagreement: study.disagreement === true,
        decided,
        needsYou: !decided,
    };
}

export function inView(study: ScreeningStudy, view: QueueView, adjudicator: boolean): boolean {
    const facts = studyFacts(study);
    switch (view) {
        case 'need':
            return needsYou(study, adjudicator);
        case 'conflicts':
            return facts.conflict;
        case 'disagreements':
            return adjudicator && facts.disagreement;
        case 'decided':
            return facts.decided;
        default:
            return true;
    }
}

/** In the adjudicator reveal, a disagreement still needs the adjudicator. */
export function needsYou(study: ScreeningStudy, adjudicator: boolean): boolean {
    const facts = studyFacts(study);
    if (facts.adjudication) return false;
    if (facts.ownHead) return adjudicator && facts.disagreement;
    return true;
}

export function batchCounts(studies: ScreeningStudy[], adjudicator: boolean): BatchCounts {
    const counts: BatchCounts = {
        need: 0,
        decided: 0,
        conflicts: 0,
        disagreements: 0,
        adjudicated: 0,
        total: studies.length,
    };
    for (const study of studies) {
        const facts = studyFacts(study);
        if (needsYou(study, adjudicator)) counts.need += 1;
        if (facts.decided) counts.decided += 1;
        if (facts.conflict) counts.conflicts += 1;
        if (facts.disagreement) counts.disagreements += 1;
        if (facts.adjudication) counts.adjudicated += 1;
    }
    return counts;
}

export function viewCount(counts: BatchCounts, view: QueueView): number {
    switch (view) {
        case 'need':
            return counts.need;
        case 'conflicts':
            return counts.conflicts;
        case 'disagreements':
            return counts.disagreements;
        case 'decided':
            return counts.decided;
        default:
            return counts.total;
    }
}

export function headsForSeat(heads: ScreeningEvent[] | undefined, seat: string): ScreeningEvent[] {
    const wanted = seat.trim();
    return (heads ?? []).filter((head) => head.seat === wanted);
}

/** One current head per seat, in the order the seats first appear. */
export function parentHeads(study: ScreeningStudy): ScreeningEvent[] {
    const bySeat = new Map<string, ScreeningEvent>();
    for (const head of study.heads ?? []) {
        if (!bySeat.has(head.seat)) bySeat.set(head.seat, head);
    }
    return [...bySeat.values()];
}

export function headsBySeat(heads: ScreeningEvent[] | undefined): [string, ScreeningEvent[]][] {
    const map = new Map<string, ScreeningEvent[]>();
    for (const head of heads ?? []) {
        const list = map.get(head.seat);
        if (list) list.push(head);
        else map.set(head.seat, [head]);
    }
    return [...map.entries()].sort(([a], [b]) => a.localeCompare(b));
}

export function formatWhen(value?: string | null): string {
    if (!value) return '';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

export const reasonPattern = /^[A-Za-z0-9][A-Za-z0-9_-]*$/;

export function reasonProblem(reason: string): string {
    const value = reason.trim();
    if (!value) return 'A reason code is required to exclude.';
    if (value.length > 64) return 'Reason code must be 64 characters or fewer.';
    if (!reasonPattern.test(value)) return 'Use letters, digits, hyphens or underscores; start with a letter or digit.';
    return '';
}

export function outcomeTone(outcome: string): string {
    switch (outcome) {
        case 'INCLUDE':
            return 'border-emerald-300 bg-emerald-50 text-emerald-900';
        case 'MAYBE':
            return 'border-amber-300 bg-amber-50 text-amber-900';
        case 'EXCLUDE':
            return 'border-zinc-300 bg-zinc-100 text-zinc-800';
        default:
            return 'border-border bg-muted text-foreground';
    }
}

function outcomeIcon(outcome: string) {
    if (outcome === 'INCLUDE') return <Check aria-hidden="true" className="size-3" />;
    if (outcome === 'EXCLUDE') return <X aria-hidden="true" className="size-3" />;
    if (outcome === 'MAYBE') return <HelpCircle aria-hidden="true" className="size-3" />;
    return null;
}

export function OutcomeBadge({ outcome, className = '' }: { outcome: string; className?: string }) {
    return (
        <span
            className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] font-semibold tracking-wide ${outcomeTone(outcome)} ${className}`}
        >
            {outcomeIcon(outcome)}
            {outcome || 'NONE'}
        </span>
    );
}

/** Keeps the exact "Your head: INCLUDE" / "Adjudicated: MAYBE" wording in one text node. */
export function HeadLine({
    label,
    outcome,
    reason,
    className = '',
}: {
    label: string;
    outcome: string;
    reason?: string | null;
    className?: string;
}) {
    return (
        <span
            className={`inline-flex flex-wrap items-center gap-x-1.5 gap-y-0.5 rounded-md border px-2 py-1 text-xs font-semibold ${outcomeTone(outcome)} ${className}`}
        >
            {label} {outcome}
            {reason ? <span className="font-mono text-[11px] font-normal">· {reason}</span> : null}
        </span>
    );
}

export function Eyebrow({ children, className = '' }: { children: ReactNode; className?: string }) {
    return (
        <p className={`text-[11px] font-semibold tracking-[0.14em] text-muted-foreground uppercase ${className}`}>
            {children}
        </p>
    );
}

export function Kbd({ children }: { children: ReactNode }) {
    return (
        <kbd
            aria-hidden="true"
            className="rounded border border-black/15 bg-white/60 px-1 font-sans text-[10px] leading-4 font-semibold text-current/70"
        >
            {children}
        </kbd>
    );
}
