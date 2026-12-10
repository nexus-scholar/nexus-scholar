import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import ResearchAudit from '../components/ResearchAudit';
import type { Draft, View } from '../research/api';
import { base } from '../research/api';
import DraftEditor from '../research/DraftEditor';
import ProtocolView from '../research/ProtocolView';
import RestorePanel, { RestoredBanner } from '../research/RestorePanel';
import WorkspacePanel from '../research/WorkspacePanel';
import { button, chip, Field, fieldTarget, goToSection, panel, primary } from '../research/ui';
import { useResearchSession } from '../research/useResearchSession';

export default function Research() {
    const [reviewsOpen, setReviewsOpen] = useState(false);
    const [view, setView] = useState<View>('draft');
    const pendingFocus = useRef<'protocol' | 'draft' | null>(null);
    const protocolHeading = useRef<HTMLHeadingElement>(null);
    const draftHeading = useRef<HTMLHeadingElement>(null);
    const reviewsButton = useRef<HTMLButtonElement>(null);
    const drawerPanel = useRef<HTMLDivElement>(null);
    const session = useResearchSession((target) => {
        setView(target);
        pendingFocus.current = target;
    });
    const { draft, snapshot, preview, receipt, readback, pending, error, busy, errorField, workspace } = session;

    useEffect(() => {
        if (pendingFocus.current === 'protocol' && view === 'protocol') {
            protocolHeading.current?.focus();
            pendingFocus.current = null;
        } else if (pendingFocus.current === 'draft' && view === 'draft' && draft) {
            draftHeading.current?.focus();
            pendingFocus.current = null;
        }
    }, [view, preview, receipt, readback, draft]);

    useEffect(() => {
        if (!reviewsOpen) return;
        drawerPanel.current?.querySelector<HTMLElement>('select, button, input')?.focus();
        const onKey = (e: KeyboardEvent) => {
            if (e.key === 'Escape') {
                e.preventDefault();
                setReviewsOpen(false);
                reviewsButton.current?.focus();
            }
        };
        document.addEventListener('keydown', onKey);
        return () => document.removeEventListener('keydown', onKey);
    }, [reviewsOpen]);

    const draftPath = draft ? `${session.path}/${encodeURIComponent(draft.id)}` : '';

    function createDraft() {
        session.write('create', session.path, 'POST', {
            template_id: 'PRISMA_SLR',
            template_version: '1',
            snapshot: { intent: {}, field_origins: {} },
        });
    }
    function createWorkspace() {
        session.write('workspace', base, 'POST', { name: session.name });
    }
    function saveDraft() {
        if (!draft) return;
        session.write('save', draftPath, 'PATCH', {
            expected_revision: draft.revision,
            template_id: draft.template_id,
            template_version: draft.template_version,
            snapshot,
        });
    }
    function confirmProtocol() {
        if (!draft || !preview) return;
        session.write('confirm', `${draftPath}/confirmations`, 'POST', {
            preview_id: preview.preview_id,
            fingerprint: preview.fingerprint,
            acknowledgments: preview.required_acknowledgments ?? [],
        });
    }
    function toggleAck(code: string, checked: boolean) {
        session.setAcks((a) => (checked ? [...a, code] : a.filter((x) => x !== code)));
    }
    function openDraft(d: Draft) {
        setReviewsOpen(false);
        session.openFromList(d);
    }

    const tabs: { key: View; label: string }[] = [
        { key: 'draft', label: 'Draft' },
        { key: 'protocol', label: 'Protocol' },
        { key: 'audit', label: 'Audit' },
    ];

    const workspacePanel = (
        <WorkspacePanel
            workspaces={session.workspaces}
            workspace={workspace}
            drafts={session.drafts}
            draftId={draft?.id}
            name={session.name}
            busy={busy}
            pending={pending}
            dirty={session.dirty}
            auditLocked={session.auditLocked}
            onName={session.setName}
            onCreateWorkspace={createWorkspace}
            onCreateDraft={createDraft}
            onOpenDraft={openDraft}
            onDownloadBackup={() => void session.downloadBackup()}
        />
    );

    return (
        <div className="research-ui min-h-screen overflow-x-clip bg-[#f6f7fa] font-sans text-zinc-950 antialiased">
            <Head title="Research · Nexus Scholar" />
            <header className="sticky top-0 z-30 border-b border-zinc-950/[0.07] bg-white/95 backdrop-blur-md">
                <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 sm:px-6">
                    <span
                        aria-hidden="true"
                        className="grid size-8 shrink-0 place-items-center rounded-lg bg-indigo-700 text-sm font-semibold text-white"
                    >
                        N
                    </span>
                    <strong className="text-[15px] font-semibold tracking-tight">Nexus Scholar</strong>
                    <label className="order-last flex min-w-0 basis-full items-center gap-2 text-sm text-zinc-600 sm:order-none sm:ml-auto sm:basis-auto">
                        <span className="sr-only">Workspace</span>
                        <select
                            aria-label="Select workspace"
                            className="min-h-10 min-w-0 max-w-full rounded-lg bg-zinc-100 px-3 text-sm font-medium text-zinc-900 hover:bg-zinc-200/70 sm:max-w-64"
                            disabled={busy}
                            value={workspace}
                            onChange={(e) => session.selectWorkspace(e.target.value)}
                        >
                            <option value="">Select workspace</option>
                            {session.workspaces.map((w) => (
                                <option key={w.id} value={w.id}>
                                    {w.name}
                                </option>
                            ))}
                        </select>
                    </label>
                    <button
                        ref={reviewsButton}
                        type="button"
                        className={`${button} ml-auto bg-indigo-50 text-indigo-800 sm:ml-0 lg:hidden`}
                        aria-haspopup="dialog"
                        aria-expanded={reviewsOpen}
                        onClick={() => setReviewsOpen(true)}
                    >
                        Reviews
                    </button>
                </div>
            </header>
            <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-6 gap-y-2 px-4 pt-3 sm:px-6">
                <h1 className="sr-only">Research workspace</h1>
                <nav aria-label="Research views" className="flex w-full gap-5 border-b border-zinc-950/10">
                    {tabs.map((t) => (
                        <button
                            key={t.key}
                            type="button"
                            aria-current={view === t.key ? 'page' : undefined}
                            onClick={() => setView(t.key)}
                            className={`min-h-11 border-b-2 px-1 text-sm font-semibold transition-colors ${view === t.key ? 'border-indigo-700 text-indigo-800' : 'border-transparent text-zinc-600 hover:text-zinc-950'}`}
                        >
                            {t.label}
                        </button>
                    ))}
                </nav>
            </div>
            {reviewsOpen && (
                <div
                    className="fixed inset-0 z-40 flex items-start justify-center bg-zinc-900/50 p-4 lg:hidden"
                    onClick={(e) => {
                        if (e.target === e.currentTarget) {
                            setReviewsOpen(false);
                            reviewsButton.current?.focus();
                        }
                    }}
                >
                    <div
                        ref={drawerPanel}
                        role="dialog"
                        aria-modal="true"
                        aria-label="Reviews and drafts"
                        className="grid max-h-[85vh] w-full max-w-md gap-4 overflow-auto rounded-3xl bg-white p-5 shadow-2xl ring-1 ring-zinc-950/10"
                    >
                        <div className="flex items-center justify-between">
                            <h2 className="text-base font-semibold tracking-tight text-zinc-950">Reviews</h2>
                            <button
                                type="button"
                                className={button}
                                onClick={() => {
                                    setReviewsOpen(false);
                                    reviewsButton.current?.focus();
                                }}
                            >
                                Close
                            </button>
                        </div>
                        {workspacePanel}
                    </div>
                </div>
            )}
            <main
                className={`mx-auto grid max-w-7xl gap-6 px-4 py-6 sm:px-6 ${workspace ? 'lg:grid-cols-[236px_minmax(0,1fr)] lg:gap-10' : ''}`}
            >
                {workspace && <aside className="hidden min-w-0 lg:block">{workspacePanel}</aside>}
                <div className="grid min-w-0 content-start gap-4">
                    <RestoredBanner flow={session.restore} />
                    {session.auditLocked && (
                        <div role="alert" className="rounded-2xl bg-red-50 p-5 text-red-900 ring-1 ring-red-600/15">
                            Audit integrity failure detected. Editing, preview and authority-changing writes are blocked
                            pending recovery. Your local edits are retained; history remains available in Audit.
                        </div>
                    )}
                    {error && (
                        <div
                            role="alert"
                            className="min-w-0 rounded-2xl bg-red-50 p-5 break-words text-red-900 ring-1 ring-red-600/15"
                        >
                            {error}
                            {errorField && draft && (
                                <span className="ml-2 inline-block">
                                    <button
                                        className={button}
                                        onClick={() => {
                                            setView('draft');
                                            goToSection(fieldTarget(errorField));
                                        }}
                                    >
                                        Go to relevant section
                                    </button>
                                </span>
                            )}
                        </div>
                    )}
                    {pending && (
                        <div className="rounded-2xl bg-amber-50 p-5 ring-1 ring-amber-600/15">
                            <p>
                                The last write did not complete successfully. Its exact request and key are retained for
                                retry.
                            </p>
                            <button
                                className={`${button} mt-2`}
                                disabled={busy || (pending.kind !== 'workspace' && session.auditLocked)}
                                onClick={() => void session.run(pending)}
                            >
                                Retry exact request
                            </button>
                            <button className={`${button} ml-2 mt-2`} disabled={busy} onClick={session.discardRetry}>
                                Discard retry
                            </button>
                        </div>
                    )}

                    {view === 'audit' &&
                        (workspace ? (
                            <ResearchAudit
                                key={workspace}
                                workspace={workspace}
                                generation={session.auditGeneration}
                                verifyDisabled={busy}
                                onVerified={(generation) => session.unlockAudit(generation)}
                                onFailure={() => session.lockAudit()}
                            />
                        ) : (
                            <section className={panel}>
                                <h2 className="text-base font-semibold tracking-tight text-zinc-950">
                                    No workspace selected
                                </h2>
                                <p className="mt-2 text-zinc-600">
                                    Select or create a workspace to see its audit history.
                                </p>
                                {session.workspaces.length === 0 && (
                                    <div className="mt-3 grid max-w-sm gap-2">
                                        <Field
                                            label="New workspace name"
                                            value={session.name}
                                            onChange={session.setName}
                                        />
                                        <button
                                            className={primary}
                                            disabled={!session.name.trim() || busy || !!pending}
                                            onClick={createWorkspace}
                                        >
                                            Create workspace
                                        </button>
                                    </div>
                                )}
                            </section>
                        ))}

                    {view === 'draft' && (
                        <>
                            {!workspace && (
                                <section className={panel}>
                                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">
                                        Create your first workspace
                                    </h2>
                                    <p className="mt-2 text-zinc-600">
                                        Workspaces keep each review’s drafts, protocol and audit history together.
                                    </p>
                                    <div className="mt-3 grid max-w-sm gap-2">
                                        <Field label="Workspace name" value={session.name} onChange={session.setName} />
                                        <button
                                            className={`${primary} justify-self-start`}
                                            disabled={!session.name.trim() || busy || !!pending}
                                            onClick={createWorkspace}
                                        >
                                            Create workspace
                                        </button>
                                    </div>
                                    <RestorePanel flow={session.restore} />
                                </section>
                            )}
                            {workspace && !draft && (
                                <section className={panel}>
                                    <h2 className="text-base font-semibold tracking-tight text-zinc-950">
                                        No draft selected
                                    </h2>
                                    <p className="mt-2 text-zinc-600">
                                        Create a Systematic draft, or open one from Reviews.
                                    </p>
                                    <button
                                        className={`${primary} mt-3`}
                                        disabled={session.auditLocked || busy || !!pending}
                                        onClick={createDraft}
                                    >
                                        New Systematic draft
                                    </button>
                                </section>
                            )}
                            {draft && (
                                <>
                                    <div className="flex min-w-0 flex-wrap items-center gap-3 px-1 pb-2">
                                        <h2
                                            ref={draftHeading}
                                            tabIndex={-1}
                                            className="min-w-0 basis-full break-words text-[clamp(1.55rem,3vw,2.25rem)] leading-tight font-semibold tracking-[-0.035em] text-zinc-950"
                                        >
                                            {session.reviewTitle}
                                        </h2>
                                        <span
                                            className={`${chip} ${session.dirty ? 'bg-amber-400/20 text-amber-800 ring-amber-600/20' : 'bg-emerald-500/10 text-emerald-700 ring-emerald-600/20'}`}
                                        >
                                            {session.dirty ? '● Unsaved edits' : '✓ Saved'}
                                        </span>
                                        <span className="text-sm text-zinc-600">
                                            Revision {draft.revision} ·{' '}
                                            {receipt ? 'Confirmed as protocol version 1' : draft.state}
                                        </span>
                                        <span className="ml-auto flex flex-wrap gap-2">
                                            {receipt ? (
                                                <button
                                                    className={primary}
                                                    onClick={() => {
                                                        pendingFocus.current = 'protocol';
                                                        setView('protocol');
                                                    }}
                                                >
                                                    View confirmed protocol
                                                </button>
                                            ) : (
                                                <>
                                                    <button
                                                        className={session.dirty ? primary : button}
                                                        disabled={
                                                            session.auditLocked ||
                                                            draft.state !== 'draft' ||
                                                            !!draft.review_id ||
                                                            !session.dirty ||
                                                            busy ||
                                                            !!pending ||
                                                            !!session.current
                                                        }
                                                        onClick={saveDraft}
                                                    >
                                                        Save draft
                                                    </button>
                                                    {preview &&
                                                    !session.dirty &&
                                                    preview.draft_revision === draft.revision ? (
                                                        <button
                                                            className={primary}
                                                            disabled={session.auditLocked || busy || !!pending}
                                                            onClick={() => {
                                                                pendingFocus.current = 'protocol';
                                                                setView('protocol');
                                                            }}
                                                        >
                                                            View staged preview
                                                        </button>
                                                    ) : (
                                                        <button
                                                            className={session.dirty ? button : primary}
                                                            disabled={
                                                                session.auditLocked ||
                                                                draft.state !== 'draft' ||
                                                                !!draft.review_id ||
                                                                session.dirty ||
                                                                busy ||
                                                                !!pending ||
                                                                !!session.current
                                                            }
                                                            onClick={() => void session.makePreview()}
                                                        >
                                                            {busy ? 'Preparing preview…' : 'Review protocol'}
                                                        </button>
                                                    )}
                                                </>
                                            )}
                                        </span>
                                    </div>
                                    {session.current && (
                                        <section className={`${panel} ring-amber-500/30`}>
                                            <h2 className="font-semibold">Draft changed elsewhere</h2>
                                            <p className="mt-1">
                                                Your edits are retained. Compare them with revision{' '}
                                                {session.current.revision}; reload discards your edits. Keeping your
                                                edits is not a merge: the next save replaces all server fields with your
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
                                                        {JSON.stringify(session.current.snapshot, null, 2)}
                                                    </pre>
                                                </div>
                                            </div>
                                            <button className={`${button} mt-3`} onClick={session.reloadCurrent}>
                                                Reload server version
                                            </button>
                                            <button className={`${button} ml-2 mt-3`} onClick={session.keepEdits}>
                                                Keep my edits on latest revision
                                            </button>
                                        </section>
                                    )}
                                    <DraftEditor
                                        snapshot={snapshot}
                                        disabled={
                                            session.auditLocked ||
                                            busy ||
                                            !!pending ||
                                            draft.state !== 'draft' ||
                                            !!draft.review_id ||
                                            !!receipt
                                        }
                                        onChange={session.edit}
                                        onRemoveQuestion={session.removeQuestion}
                                    />
                                </>
                            )}
                        </>
                    )}

                    {view === 'protocol' && (
                        <ProtocolView
                            flow={{
                                draft,
                                preview,
                                receipt,
                                readback,
                                acks: session.acks,
                                dirty: session.dirty,
                                busy,
                                pending,
                                auditLocked: session.auditLocked,
                                current: session.current,
                                previewStale: session.previewStale,
                                reviewTitle: session.reviewTitle,
                                snapshotLanguageOrigin: session.snapshotLanguageOrigin,
                                heading: protocolHeading,
                                onAck: toggleAck,
                                onPreview: () => void session.makePreview(),
                                onConfirm: confirmProtocol,
                                onRetryReadback: (r) => void session.retryReadback(r),
                                onViewAudit: () => setView('audit'),
                                onViewDraft: () => setView('draft'),
                            }}
                        />
                    )}
                </div>
            </main>
        </div>
    );
}
