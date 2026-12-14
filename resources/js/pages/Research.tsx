import { useCallback, useEffect, useRef, useState } from 'react';

import ResearchAudit from '../components/ResearchAudit';
import AiDrawer from '../research/AiDrawer';
import AssistancePanel from '../research/AssistancePanel';
import type { AssistanceRun, Draft, View } from '../research/api';
import { base } from '../research/api';
import ChasePanel from '../research/ChasePanel';
import CorpusWorkflow from '../research/CorpusWorkflow';
import DraftEditor, { DraftOutline } from '../research/DraftEditor';
import DraftHeader from '../research/DraftHeader';
import DiscoveryPanel from '../research/DiscoveryPanel';
import ProtocolView from '../research/ProtocolView';
import ReconPanel from '../research/ReconPanel';
import ResearchFrame from '../research/ResearchFrame';
import RestorePanel, { RestoredBanner } from '../research/RestorePanel';
import SettingsPanel from '../research/SettingsPanel';
import WorkspacePanel from '../research/WorkspacePanel';
import { button, Field, fieldTarget, goToSection, panel, primary } from '../research/ui';
import { useResearchSession } from '../research/useResearchSession';

export default function Research() {
    const [reviewsOpen, setReviewsOpen] = useState(false);
    const [aiOpen, setAiOpen] = useState(false);
    const [aiRun, setAiRun] = useState<AssistanceRun | null>(null);
    const [openSection, setOpenSection] = useState('review-details');
    const [brief, setBrief] = useState(() => {
        try {
            return sessionStorage.getItem('nexus-research-brief') ?? '';
        } catch {
            return '';
        }
    });
    useEffect(() => {
        try {
            sessionStorage.setItem('nexus-research-brief', brief);
        } catch {
            /* Brief persistence is optional; state remains authoritative in-tab. */
        }
    }, [brief]);
    const [view, setView] = useState<View>('draft');
    const pendingFocus = useRef<'protocol' | 'draft' | null>(null);
    const protocolHeading = useRef<HTMLHeadingElement>(null);
    const draftHeading = useRef<HTMLHeadingElement>(null);
    const reviewsButton = useRef<HTMLButtonElement>(null);
    const drawerPanel = useRef<HTMLDivElement>(null);
    const aiButton = useRef<HTMLButtonElement>(null);
    const closeAI = useCallback(() => setAiOpen(false), []);
    function openDraftSection(id: string) {
        setOpenSection(id);
        window.requestAnimationFrame(() => window.requestAnimationFrame(() => goToSection(id)));
    }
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
    const reviewId = receipt?.review_id || draft?.review_id || '';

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
        <div className="research-ui min-h-screen bg-[#f8fafb] font-sans text-[#182a3a] antialiased">
            <ResearchFrame
                workspaces={session.workspaces}
                workspace={workspace}
                busy={busy}
                view={view}
                onView={setView}
                reviewsOpen={reviewsOpen}
                onReviewsOpen={setReviewsOpen}
                reviewsButton={reviewsButton}
                drawerPanel={drawerPanel}
                workspacePanel={workspacePanel}
                onSelectWorkspace={session.selectWorkspace}
            >
                <main className="mx-auto w-full max-w-6xl px-4 py-6 sm:px-7 lg:py-8">
                    <div className="grid min-w-0 content-start gap-4">
                        <RestoredBanner flow={session.restore} />
                        {session.auditLocked && (
                            <div role="alert" className="rounded-2xl bg-red-50 p-5 text-red-900 ring-1 ring-red-600/15">
                                Audit integrity failure detected. Editing, preview and authority-changing writes are
                                blocked pending recovery. Your local edits are retained; history remains available in
                                Audit.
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
                                                openDraftSection(fieldTarget(errorField));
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
                                    The last write did not complete successfully. Its exact request and key are retained
                                    for retry.
                                </p>
                                <button
                                    className={`${button} mt-2`}
                                    disabled={busy || (pending.kind !== 'workspace' && session.auditLocked)}
                                    onClick={() => void session.run(pending)}
                                >
                                    Retry exact request
                                </button>
                                <button
                                    className={`${button} ml-2 mt-2`}
                                    disabled={busy}
                                    onClick={session.discardRetry}
                                >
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
                                        <h2 className="font-serif text-4xl">Create your first workspace</h2>
                                        <p className="mt-2 text-zinc-600">
                                            Workspaces keep each review’s drafts, protocol and audit history together.
                                        </p>
                                        <div className="mt-3 grid max-w-sm gap-2">
                                            <Field
                                                label="Workspace name"
                                                value={session.name}
                                                onChange={session.setName}
                                            />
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
                                        <h2 className="font-serif text-4xl">Build your protocol</h2>
                                        <p className="mt-2 text-zinc-600">
                                            Start a Systematic review with a brief, or open a draft from Reviews.
                                        </p>
                                        <div className="mt-3 grid max-w-xl gap-2">
                                            <Field
                                                label="Your research brief"
                                                multiline
                                                value={brief}
                                                onChange={setBrief}
                                            />
                                        </div>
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
                                        <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_210px]">
                                            <DraftOutline openSection={openSection} onOpenSection={openDraftSection} />
                                            <div className="grid min-w-0 gap-4 xl:col-start-1 xl:row-start-1">
                                                <DraftHeader
                                                    draft={draft}
                                                    snapshot={snapshot}
                                                    preview={preview}
                                                    receipt={receipt}
                                                    dirty={session.dirty}
                                                    busy={busy}
                                                    pending={pending}
                                                    auditLocked={session.auditLocked}
                                                    current={session.current}
                                                    reviewTitle={session.reviewTitle}
                                                    heading={draftHeading}
                                                    aiOpen={aiOpen}
                                                    aiButton={aiButton}
                                                    aiRunStatus={aiRun?.status ?? null}
                                                    onOpenAI={() => setAiOpen(true)}
                                                    onSave={saveDraft}
                                                    onPreview={() => void session.makePreview()}
                                                    onViewProtocol={() => {
                                                        pendingFocus.current = 'protocol';
                                                        setView('protocol');
                                                    }}
                                                    onReloadCurrent={session.reloadCurrent}
                                                    onKeepEdits={session.keepEdits}
                                                />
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
                                                    openSection={openSection}
                                                    onOpenSection={setOpenSection}
                                                    onChange={session.edit}
                                                    onRemoveQuestion={session.removeQuestion}
                                                />
                                            </div>
                                        </div>
                                        <AiDrawer open={aiOpen} onClose={closeAI} trigger={aiButton}>
                                            <AssistancePanel
                                                key={draft.id}
                                                workspace={workspace}
                                                draft={draft}
                                                brief={brief}
                                                onBrief={setBrief}
                                                dirty={session.dirty}
                                                disabled={
                                                    session.auditLocked ||
                                                    busy ||
                                                    !!pending ||
                                                    draft.state !== 'draft' ||
                                                    !!draft.review_id
                                                }
                                                onFreshDraft={session.adoptFreshDraft}
                                                onRunChange={setAiRun}
                                            />
                                        </AiDrawer>
                                    </>
                                )}
                            </>
                        )}

                        {view === 'settings' && <SettingsPanel />}

                        {view === 'protocol' && (
                            <ProtocolView
                                flow={{
                                    workspace,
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
                                    onViewCorpus: () => setView('corpus'),
                                    onViewDraft: () => setView('draft'),
                                }}
                            />
                        )}
                        {(view === 'corpus' || view === 'screening' || view === 'discovery') && !reviewId && (
                            <section className={panel}>
                                <h2 className="font-serif text-4xl">
                                    {view === 'corpus' ? 'Corpus' : view === 'screening' ? 'Screening' : 'Find studies'}
                                </h2>
                                <p className="mt-2 text-slate-600">Open an approved review to continue.</p>
                                <button type="button" className={`${button} mt-3`} onClick={() => setView('protocol')}>
                                    Open protocol
                                </button>
                            </section>
                        )}
                        {view === 'recon' && !draft && (
                            <section className={panel}>
                                <h2 className="font-serif text-4xl">Recon</h2>
                                <p className="mt-2 text-slate-600">Open a draft to freeze a reconnaissance origin.</p>
                                <button type="button" className={`${button} mt-3`} onClick={() => setView('draft')}>
                                    Open draft
                                </button>
                            </section>
                        )}
                        {workspace && reviewId && (
                            <DiscoveryPanel
                                key={`discovery/${workspace}/${reviewId}`}
                                workspace={workspace}
                                reviewId={reviewId}
                                title={session.reviewTitle}
                                fingerprint={receipt?.fingerprint || readback?.fingerprint || ''}
                                view={view}
                                disabled={session.auditLocked || busy}
                                onView={setView}
                            />
                        )}
                        <ChasePanel
                            key={`chase/${workspace}/${draft?.id ?? reviewId}`}
                            workspace={workspace}
                            draft={draft}
                            reviewId={reviewId}
                            view={view}
                            disabled={session.auditLocked || busy}
                        />
                        {workspace && draft && (
                            <ReconPanel
                                key={`recon/${workspace}/${draft.id}/${draft.revision}`}
                                workspace={workspace}
                                draft={draft}
                                view={view}
                                disabled={session.auditLocked || busy}
                            />
                        )}
                        {workspace && reviewId && (
                            <CorpusWorkflow
                                key={`${workspace}/${reviewId}`}
                                workspace={workspace}
                                reviewId={reviewId}
                                title={session.reviewTitle}
                                view={view}
                                disabled={session.auditLocked || busy}
                                onView={setView}
                            />
                        )}
                    </div>
                </main>
            </ResearchFrame>
        </div>
    );
}
