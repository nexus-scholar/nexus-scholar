import type { RefObject } from 'react';

import type { Draft, Pending, Preview, Receipt, Snapshot } from './api';
import { button, chip, panel, primary } from './ui';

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
                    className="min-w-0 basis-full break-words text-[clamp(1.55rem,3vw,2.25rem)] leading-tight font-semibold tracking-[-0.035em] text-zinc-950"
                >
                    {reviewTitle}
                </h2>
                <span
                    className={`${chip} ${dirty ? 'bg-amber-400/20 text-amber-800 ring-amber-600/20' : 'bg-emerald-500/10 text-emerald-700 ring-emerald-600/20'}`}
                >
                    {dirty ? '● Unsaved edits' : '✓ Saved'}
                </span>
                <span className="text-sm text-zinc-600">
                    Revision {draft.revision} · {receipt ? 'Confirmed as protocol version 1' : draft.state}
                </span>
                <span className="ml-auto flex flex-wrap gap-2">
                    {receipt ? (
                        <button className={primary} onClick={onViewProtocol}>
                            View confirmed protocol
                        </button>
                    ) : (
                        <>
                            <button
                                className={dirty ? primary : button}
                                disabled={auditLocked || closed || !dirty || busy || !!pending}
                                onClick={onSave}
                            >
                                Save draft
                            </button>
                            {preview && !dirty && preview.draft_revision === draft.revision ? (
                                <button
                                    className={primary}
                                    disabled={auditLocked || busy || !!pending}
                                    onClick={onViewProtocol}
                                >
                                    View staged preview
                                </button>
                            ) : (
                                <button
                                    className={dirty ? button : primary}
                                    disabled={auditLocked || closed || dirty || busy || !!pending}
                                    onClick={onPreview}
                                >
                                    {busy ? 'Preparing preview…' : 'Review protocol'}
                                </button>
                            )}
                        </>
                    )}
                </span>
            </div>
            {current && (
                <section className={`${panel} ring-amber-500/30`}>
                    <h2 className="font-semibold">Draft changed elsewhere</h2>
                    <p className="mt-1">
                        Your edits are retained. Compare them with revision {current.revision}; reload discards your
                        edits. Keeping your edits is not a merge: the next save replaces all server fields with your
                        version.
                    </p>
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
                    <button className={`${button} mt-3`} onClick={onReloadCurrent}>
                        Reload server version
                    </button>
                    <button className={`${button} ml-2 mt-3`} onClick={onKeepEdits}>
                        Keep my edits on latest revision
                    </button>
                </section>
            )}
        </>
    );
}
