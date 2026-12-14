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
                    <div className="mt-3 grid min-w-0 gap-2 md:grid-cols-2">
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
