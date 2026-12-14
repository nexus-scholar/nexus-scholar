import type { RefObject } from 'react';
import { Sparkles } from 'lucide-react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';

import type { Draft, Pending, Preview, Receipt, Snapshot } from './api';

function runDot(status: string): string {
    if (status === 'queued' || status === 'running') return 'bg-amber-500 animate-pulse';
    if (status === 'succeeded') return 'bg-emerald-500';
    if (status === 'failed') return 'bg-red-500';
    return 'bg-zinc-400';
}

const conflictFieldLabels: Record<string, string> = {
    title: 'Title',
    lead_researcher: 'Lead researcher',
    unit_of_analysis: 'Unit of analysis',
    epistemological_rationale: 'Epistemological rationale',
    project_slug: 'Project slug',
    research_questions: 'Research questions',
    inclusion_criteria: 'Inclusion criteria',
    exclusion_criteria: 'Exclusion criteria',
    core_concepts: 'Search plan',
    target_databases: 'Target databases',
    start_year: 'Start year',
    end_year: 'End year',
    language_scope: 'Language scope',
};
const conflictFieldOrder = Object.keys(conflictFieldLabels);

function shortValue(value: unknown, max = 44): string {
    if (value === undefined || value === null || value === '') return '(empty)';
    const text = typeof value === 'string' ? value : JSON.stringify(value);
    if (!text) return '(empty)';
    return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

type ConflictChange = { key: string; label: string; hint: string };

// Field-level summary of a stale-draft conflict: old (server) -> new (local).
function conflictChanges(local: Snapshot, server: Snapshot): ConflictChange[] {
    const keys = [...new Set([...Object.keys(server.intent), ...Object.keys(local.intent)])];
    const rank = (key: string) => {
        const index = conflictFieldOrder.indexOf(key);
        return index === -1 ? conflictFieldOrder.length : index;
    };
    const changes: ConflictChange[] = keys
        .filter((key) => JSON.stringify(local.intent[key]) !== JSON.stringify(server.intent[key]))
        .sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
        .map((key) => {
            const before = server.intent[key];
            const after = local.intent[key];
            const hint =
                Array.isArray(before) || Array.isArray(after)
                    ? `${Array.isArray(before) ? before.length : 0} → ${Array.isArray(after) ? after.length : 0}`
                    : `${shortValue(before)} → ${shortValue(after)}`;
            return { key, label: conflictFieldLabels[key] ?? key.replaceAll('_', ' '), hint };
        });
    const localOrigins = local.field_origins ?? {};
    const serverOrigins = server.field_origins ?? {};
    const changedOrigins = [...new Set([...Object.keys(serverOrigins), ...Object.keys(localOrigins)])].filter(
        (key) => localOrigins[key] !== serverOrigins[key],
    );
    if (changedOrigins.length > 0) {
        changes.push({
            key: 'field_origins',
            label: 'Field origins',
            hint: `${changedOrigins.length} changed`,
        });
    }
    return changes;
}

export default function DraftHeader({
    draft,
    snapshot,
    preview,
    receipt,
    dirty,
    busy,
    pending,
    auditLocked,
    current,
    reviewTitle,
    heading,
    aiOpen,
    aiButton,
    aiRunStatus,
    onOpenAI,
    onSave,
    onPreview,
    onViewProtocol,
    onReloadCurrent,
    onKeepEdits,
}: {
    draft: Draft;
    snapshot: Snapshot;
    preview: Preview | null;
    receipt: Receipt | null;
    dirty: boolean;
    busy: boolean;
    pending: Pending | null;
    auditLocked: boolean;
    current: Draft | null;
    reviewTitle: string;
    heading: RefObject<HTMLHeadingElement | null>;
    aiOpen: boolean;
    aiButton: RefObject<HTMLButtonElement | null>;
    aiRunStatus: string | null;
    onOpenAI: () => void;
    onSave: () => void;
    onPreview: () => void;
    onViewProtocol: () => void;
    onReloadCurrent: () => void;
    onKeepEdits: () => void;
}) {
    const closed = draft.state !== 'draft' || !!draft.review_id || !!current;
    const changes = current ? conflictChanges(snapshot, current.snapshot) : [];
    return (
        <>
            <div className="flex min-w-0 flex-wrap items-center gap-3 px-1 pb-2">
                <h2
                    ref={heading}
                    tabIndex={-1}
                    className="min-w-0 basis-full break-words font-serif text-[clamp(2rem,4vw,3.25rem)] leading-tight text-[#182a3a]"
                >
                    {reviewTitle}
                </h2>
                <Badge variant={dirty ? 'secondary' : 'default'}>{dirty ? '● Unsaved edits' : '✓ Saved'}</Badge>
                <span className="text-sm text-muted-foreground">
                    Revision {draft.revision} · {receipt ? 'Confirmed as protocol version 1' : draft.state}
                </span>
                <span className="ml-auto flex flex-wrap gap-2">
                    <Button
                        ref={aiButton}
                        variant="outline"
                        aria-haspopup="dialog"
                        aria-expanded={aiOpen}
                        onClick={onOpenAI}
                    >
                        <Sparkles aria-hidden="true" />
                        AI
                        {aiRunStatus && (
                            <>
                                <span aria-hidden="true" className={`size-2 rounded-full ${runDot(aiRunStatus)}`} />
                                <span className="sr-only">AI run {aiRunStatus}</span>
                            </>
                        )}
                    </Button>
                    {receipt ? (
                        <Button onClick={onViewProtocol}>View confirmed protocol</Button>
                    ) : (
                        <>
                            <Button
                                variant={dirty ? 'default' : 'outline'}
                                disabled={auditLocked || closed || !dirty || busy || !!pending}
                                onClick={onSave}
                            >
                                Save draft
                            </Button>
                            {preview && !dirty && preview.draft_revision === draft.revision ? (
                                <Button disabled={auditLocked || busy || !!pending} onClick={onViewProtocol}>
                                    View staged preview
                                </Button>
                            ) : (
                                <Button
                                    variant={dirty ? 'outline' : 'default'}
                                    disabled={auditLocked || closed || dirty || busy || !!pending}
                                    onClick={onPreview}
                                >
                                    {busy ? 'Preparing preview…' : 'Review protocol'}
                                </Button>
                            )}
                        </>
                    )}
                </span>
            </div>
            {current && (
                <Alert>
                    <AlertTitle>Draft changed elsewhere</AlertTitle>
                    <AlertDescription>
                        Your edits are retained. Compare them with revision {current.revision}; reload discards your
                        edits. Keeping your edits is not a merge: the next save replaces all server fields with your
                        version.
                    </AlertDescription>
                    {changes.length === 0 ? (
                        <p className="mt-3 text-sm">No field-level differences were found.</p>
                    ) : (
                        <ul aria-label="Changed fields" className="mt-3 grid gap-1.5 text-sm">
                            {changes.map((change) => (
                                <li key={change.key} className="min-w-0 break-words">
                                    <span className="font-medium">{change.label}:</span>{' '}
                                    <span className="font-mono text-xs text-muted-foreground">{change.hint}</span>
                                </li>
                            ))}
                        </ul>
                    )}
                    <details className="mt-3 min-w-0">
                        <summary className="w-fit cursor-pointer text-sm text-muted-foreground">Raw JSON</summary>
                        <div className="mt-2 grid min-w-0 gap-2 md:grid-cols-2">
                            <div className="min-w-0">
                                <h3 className="font-medium">Your edits</h3>
                                <pre className="max-h-72 min-w-0 overflow-auto whitespace-pre-wrap break-all text-xs">
                                    {JSON.stringify(snapshot, null, 2)}
                                </pre>
                            </div>
                            <div className="min-w-0">
                                <h3 className="font-medium">Server revision</h3>
                                <pre className="max-h-72 min-w-0 overflow-auto whitespace-pre-wrap break-all text-xs">
                                    {JSON.stringify(current.snapshot, null, 2)}
                                </pre>
                            </div>
                        </div>
                    </details>
                    <div className="mt-3 flex flex-wrap gap-2">
                        <Button variant="outline" onClick={onReloadCurrent}>
                            Reload server version
                        </Button>
                        <Button variant="outline" onClick={onKeepEdits}>
                            Keep my edits on latest revision
                        </Button>
                    </div>
                </Alert>
            )}
        </>
    );
}
