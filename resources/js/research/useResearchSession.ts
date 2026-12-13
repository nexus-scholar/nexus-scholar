import { useEffect, useRef, useState } from 'react';

import type {
    Draft,
    Pending,
    Preview,
    Problem,
    Readback,
    Receipt,
    RestoreInspection,
    RestoreStatus,
    Snapshot,
    Workspace,
} from './api';
import { base, problem, request, xsrfToken } from './api';
import { text } from './format';
import type { RestoreFlow, RestoreStage } from './RestorePanel';

const blank = (): Snapshot => ({ intent: {}, field_origins: {} });
const id = () => crypto.randomUUID();
const retryStorage = 'nexus-research-confirmation-retry';

export type Navigate = (target: 'draft' | 'protocol') => void;

export function useResearchSession(navigate?: Navigate) {
    const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
    const [workspace, setWorkspace] = useState('');
    const [name, setName] = useState('');
    const [drafts, setDrafts] = useState<Draft[]>([]);
    const [draft, setDraft] = useState<Draft | null>(null);
    const [snapshot, setSnapshot] = useState<Snapshot>(blank);
    const [preview, setPreview] = useState<Preview | null>(null);
    const [acks, setAcks] = useState<string[]>([]);
    const [receipt, setReceipt] = useState<Receipt | null>(null);
    const [readback, setReadback] = useState<Readback | null>(null);
    const [current, setCurrent] = useState<Draft | null>(null);
    const [pending, setPending] = useState<Pending | null>(null);
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);
    const [errorField, setErrorField] = useState('');
    const [auditLocks, setAuditLocks] = useState<Record<string, boolean>>({});
    const [restoreStage, setRestoreStage] = useState<RestoreStage>('idle');
    const [restoreFile, setRestoreFile] = useState<File | null>(null);
    const [restoreInspection, setRestoreInspection] = useState<RestoreInspection | null>(null);
    const [restoreOutcome, setRestoreOutcome] = useState<RestoreStatus | null>(null);
    const [restoreAcknowledged, setRestoreAcknowledged] = useState(false);
    const [restoreMessage, setRestoreMessage] = useState('');
    const auditGenerations = useRef<Record<string, number>>({});
    const workspaceGeneration = useRef(0);
    const selectionGeneration = useRef(0);

    const dirty = !!draft && JSON.stringify(snapshot) !== JSON.stringify(draft.snapshot);
    const path = `${base}/${encodeURIComponent(workspace)}/drafts`;
    const auditLocked = !!auditLocks[workspace];
    const reviewTitle =
        text((draft ? snapshot.intent.title : undefined) || draft?.snapshot.intent.title) || 'Untitled draft';
    const previewStale = !!preview && !!draft && (preview.draft_revision !== draft.revision || dirty);
    const snapshotLanguageOrigin = snapshot.intent.language_scope
        ? 'researcher'
        : (draft?.snapshot.field_origins ?? {})['language_scope'] === 'researcher' &&
            draft?.snapshot.intent.language_scope
          ? 'researcher'
          : 'template';

    useEffect(() => {
        void loadWorkspaces();
        try {
            const saved = sessionStorage.getItem(retryStorage);
            if (saved) {
                const operation = JSON.parse(saved) as Pending;
                if (operation.kind === 'confirm' && operation.workspace) {
                    setWorkspace(operation.workspace);
                    setPending(operation);
                    void loadDrafts(operation.workspace);
                }
            }
        } catch {
            /* Storage is optional; the current tab can still retry. */
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    async function loadWorkspaces() {
        try {
            setWorkspaces((await request<{ items: Workspace[] }>(base)).items);
        } catch (e) {
            setError((e as Error).message);
        }
    }

    async function loadDrafts(w: string) {
        const generation = ++workspaceGeneration.current;
        try {
            const result = await request<{ items: Draft[] }>(`${base}/${encodeURIComponent(w)}/drafts`);
            if (generation === workspaceGeneration.current) setDrafts(result.items);
        } catch (e) {
            if (generation === workspaceGeneration.current) setError((e as Error).message);
        }
    }

    function open(d: Draft) {
        const selection = ++selectionGeneration.current;
        setDraft(d);
        setSnapshot(d.snapshot);
        setCurrent(null);
        setPreview(null);
        setReceipt(null);
        setReadback(null);
        setAcks([]);
        setError('');
        setErrorField('');
        navigate?.('draft');
        if (d.review_id) {
            const generation = workspaceGeneration.current;
            void request<Readback>(
                `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(d.review_id)}/protocols/1`,
            )
                .then((result) => {
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current) {
                        setReadback(result);
                        setReceipt(result.receipt);
                    }
                })
                .catch((e: unknown) => {
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current)
                        failure(e);
                });
        }
    }

    function clearPending() {
        setPending(null);
        try {
            sessionStorage.removeItem(retryStorage);
        } catch {
            /* Optional storage. */
        }
    }

    function selectWorkspace(w: string) {
        if (busy) return;
        if ((dirty || pending) && !window.confirm('Discard unsaved edits or an unresolved request?')) return;
        selectionGeneration.current++;
        setWorkspace(w);
        setDraft(null);
        setSnapshot(blank());
        setDrafts([]);
        setPreview(null);
        setReceipt(null);
        setReadback(null);
        setCurrent(null);
        clearPending();
        setError('');
        navigate?.('draft');
        if (w) void loadDrafts(w);
        else workspaceGeneration.current++;
    }

    function edit(field: string, value: unknown) {
        setSnapshot((s) => {
            const intent = { ...s.intent };
            const origins = { ...s.field_origins };
            if (value === undefined) {
                delete intent[field];
                delete origins[field];
            } else {
                intent[field] = value;
                origins[field] = 'researcher';
            }
            return { intent, field_origins: origins };
        });
        setPreview(null);
        setAcks([]);
    }

    function removeQuestion(index: number) {
        setSnapshot((s) => {
            const questions = s.intent.research_questions ?? [];
            const removed = questions[index];
            if (!removed) return s;
            const withoutLinks = (list?: Snapshot['intent']['inclusion_criteria']) =>
                (list ?? []).map((c) =>
                    c?.maps_to_rqs?.includes(removed.row_id)
                        ? { ...c, maps_to_rqs: c.maps_to_rqs.filter((x) => x !== removed.row_id) }
                        : c,
                );
            return {
                ...s,
                intent: {
                    ...s.intent,
                    research_questions: questions.filter((_, n) => n !== index),
                    inclusion_criteria: withoutLinks(s.intent.inclusion_criteria),
                    exclusion_criteria: withoutLinks(s.intent.exclusion_criteria),
                },
            };
        });
        setPreview(null);
    }

    function failure(e: unknown) {
        const err = e as Error & { detail?: Problem };
        if (err.detail?.code === 'INTEGRITY_FAILURE' && workspace) {
            auditGenerations.current[workspace] = (auditGenerations.current[workspace] ?? 0) + 1;
            setAuditLocks((locks) => ({ ...locks, [workspace]: true }));
        }
        setError([err.detail?.code, err.detail?.field, err.message].filter(Boolean).join(' · '));
        setErrorField(err.detail?.field ?? '');
        if (err.detail?.code === 'STALE_DRAFT' && draft) {
            const generation = workspaceGeneration.current;
            const selection = selectionGeneration.current;
            void request<Draft>(`${path}/${encodeURIComponent(draft.id)}`)
                .then((result) => {
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current)
                        setCurrent(result);
                })
                .catch((x: Error) => {
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current)
                        setError(x.message);
                });
        }
    }

    async function run(operation: Pending) {
        if (operation.kind !== 'workspace' && auditLocks[operation.workspace || workspace]) return;
        if (operation.kind !== 'workspace') {
            const w = operation.workspace || workspace;
            auditGenerations.current[w] = (auditGenerations.current[w] ?? 0) + 1;
        }
        setPending(operation);
        setBusy(true);
        setError('');
        if (operation.kind === 'confirm') {
            try {
                sessionStorage.setItem(retryStorage, JSON.stringify(operation));
            } catch {
                /* Retry remains available in this tab. */
            }
        }
        try {
            const result = await request<Workspace | Draft | Receipt>(
                operation.path,
                operation.method,
                operation.body,
                operation.key,
            );
            if (operation.kind !== 'workspace') {
                const w = operation.workspace || workspace;
                auditGenerations.current[w] = (auditGenerations.current[w] ?? 0) + 1;
            }
            clearPending();
            if (operation.kind === 'workspace') {
                const w = result as Workspace;
                await loadWorkspaces();
                setName('');
                setWorkspace(w.id);
                setDraft(null);
                setDrafts([]);
                setPreview(null);
                setReceipt(null);
                setReadback(null);
                navigate?.('draft');
                void loadDrafts(w.id);
            } else if (operation.kind === 'confirm') {
                const r = result as Receipt;
                setReceipt(r);
                setDraft((d) => (d ? { ...d, state: 'confirmed', review_id: r.review_id } : d));
                setDrafts([]);
                navigate?.('protocol');
                await loadDrafts(operation.workspace || workspace);
                try {
                    setReadback(
                        await request<Readback>(
                            `${base}/${encodeURIComponent(operation.workspace || workspace)}/reviews/${encodeURIComponent(r.review_id)}/protocols/${r.protocol_version}`,
                        ),
                    );
                } catch (e) {
                    failure(e);
                }
            } else {
                open(result as Draft);
                await loadDrafts(workspace);
            }
        } catch (e) {
            failure(e);
        } finally {
            setBusy(false);
        }
    }

    function write(kind: Pending['kind'], target: string, method: string, data: unknown) {
        if (kind !== 'workspace' && auditLocked) return;
        void run({ kind, path: target, method, body: JSON.stringify(data), key: id(), workspace });
    }

    async function downloadBackup() {
        if (!workspace) return;
        setBusy(true);
        setError('');
        try {
            const response = await fetch(`${base}/${encodeURIComponent(workspace)}/backups`, {
                method: 'POST',
                credentials: 'same-origin',
                cache: 'no-store',
                headers: { Accept: 'application/zip', 'X-XSRF-TOKEN': xsrfToken() },
            });
            if (!response.ok) throw await problem(response);
            const blob = await response.blob();
            const disposition = response.headers.get('Content-Disposition') ?? '';
            const filename = /filename="?([^";]+)"?/i.exec(disposition)?.[1] ?? `nexus-workspace-${workspace}.zip`;
            const url = URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = url;
            link.download = filename;
            link.click();
            URL.revokeObjectURL(url);
        } catch (e) {
            failure(e);
        } finally {
            setBusy(false);
        }
    }

    function resetRestore() {
        setRestoreStage('idle');
        setRestoreFile(null);
        setRestoreInspection(null);
        setRestoreOutcome(null);
        setRestoreAcknowledged(false);
        setRestoreMessage('');
    }

    function adoptRestored(status: RestoreStatus) {
        const restored = status.workspace;
        setName('');
        setWorkspace(restored.id);
        setDraft(null);
        setSnapshot(blank());
        setDrafts([]);
        setPreview(null);
        setReceipt(null);
        setReadback(null);
        setCurrent(null);
        clearPending();
        setError('');
        navigate?.('draft');
        void loadDrafts(restored.id);
    }

    async function inspectRestore() {
        if (!restoreFile) return;
        setBusy(true);
        setError('');
        setRestoreMessage('');
        setRestoreInspection(null);
        setRestoreOutcome(null);
        setRestoreAcknowledged(false);
        setRestoreStage('inspecting');
        try {
            const form = new FormData();
            form.append('package', restoreFile);
            const response = await fetch('/api/v1/research/workspace-restores', {
                method: 'POST',
                credentials: 'same-origin',
                cache: 'no-store',
                headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
                body: form,
            });
            if (!response.ok) throw await problem(response);
            setRestoreInspection((await response.json()) as RestoreInspection);
            setRestoreStage('ready');
        } catch (e) {
            setRestoreMessage((e as Error).message);
            setRestoreStage('rejected');
        } finally {
            setBusy(false);
        }
    }

    async function confirmRestore() {
        if (!restoreInspection || !restoreAcknowledged) return;
        setBusy(true);
        setError('');
        setRestoreMessage('');
        setRestoreStage('restoring');
        try {
            const response = await fetch(
                `/api/v1/research/workspace-restores/${encodeURIComponent(restoreInspection.restore_id)}/confirmations`,
                {
                    method: 'POST',
                    credentials: 'same-origin',
                    cache: 'no-store',
                    headers: {
                        Accept: 'application/json',
                        'Content-Type': 'application/json',
                        'X-XSRF-TOKEN': xsrfToken(),
                    },
                    body: JSON.stringify({
                        manifest_digest: restoreInspection.manifest_digest,
                        acknowledgment: 'RESTORE_AND_TAKE_OWNERSHIP',
                    }),
                },
            );
            if (!response.ok) throw await problem(response);
            const status = (await response.json()) as RestoreStatus;
            setRestoreOutcome(status);
            setRestoreStage('restored');
            await loadWorkspaces();
            adoptRestored(status);
        } catch (e) {
            setRestoreMessage((e as Error).message);
            setRestoreStage('rejected');
        } finally {
            setBusy(false);
        }
    }

    async function makePreview() {
        if (!draft || auditLocked) return;
        setBusy(true);
        setError('');
        setPreview(null);
        setAcks([]);
        try {
            const p = await request<Preview>(
                `${path}/${encodeURIComponent(draft.id)}/previews`,
                'POST',
                JSON.stringify({ expected_revision: draft.revision }),
            );
            setPreview(p);
            setAcks([]);
            navigate?.('protocol');
        } catch (e) {
            failure(e);
        } finally {
            setBusy(false);
        }
    }

    async function retryReadback(r: Receipt) {
        const selection = selectionGeneration.current;
        const generation = workspaceGeneration.current;
        try {
            const result = await request<Readback>(
                `${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(r.review_id)}/protocols/${r.protocol_version}`,
            );
            if (selection === selectionGeneration.current && generation === workspaceGeneration.current)
                setReadback(result);
        } catch (e) {
            if (selection === selectionGeneration.current && generation === workspaceGeneration.current) failure(e);
        }
    }

    function openFromList(d: Draft) {
        if (dirty && !window.confirm('Discard unsaved edits?')) return;
        open(d);
    }

    function reloadCurrent() {
        if (!current) return;
        setPending(null);
        open(current);
    }

    function keepEdits() {
        if (!current) return;
        setDraft(current);
        setCurrent(null);
        setPending(null);
    }

    // Adopt a freshly read server draft (assistance apply/replay paths):
    // update the saved revision, keep local unsaved edits on top of it
    // (the existing keep-my-edits semantics), otherwise show server content.
    function adoptFreshDraft(fresh: Draft) {
        const wasDirty = dirty;
        const revisionChanged = !draft || fresh.revision !== draft.revision;
        setDraft(fresh);
        setDrafts((list) => list.map((d) => (d.id === fresh.id ? fresh : d)));
        if (!wasDirty) setSnapshot(fresh.snapshot);
        setCurrent(null);
        if (revisionChanged) {
            setPreview(null);
            setAcks([]);
        }
    }

    function discardRetry() {
        clearPending();
        setPreview(null);
        setAcks([]);
    }

    function lockAudit() {
        if (!workspace) return;
        auditGenerations.current[workspace] = (auditGenerations.current[workspace] ?? 0) + 1;
        setAuditLocks((locks) => ({ ...locks, [workspace]: true }));
    }

    function unlockAudit(generation: number): boolean {
        if (!workspace || (auditGenerations.current[workspace] ?? 0) !== generation) return false;
        setAuditLocks((locks) => ({ ...locks, [workspace]: false }));
        return true;
    }

    const restore: RestoreFlow = {
        stage: restoreStage,
        file: restoreFile,
        inspection: restoreInspection,
        outcome: restoreOutcome,
        acknowledged: restoreAcknowledged,
        message: restoreMessage,
        busy,
        setFile: setRestoreFile,
        setAcknowledged: setRestoreAcknowledged,
        inspect: () => void inspectRestore(),
        confirm: () => void confirmRestore(),
        reset: resetRestore,
    };

    return {
        workspaces,
        workspace,
        name,
        setName,
        drafts,
        draft,
        snapshot,
        preview,
        acks,
        setAcks,
        receipt,
        readback,
        current,
        pending,
        error,
        busy,
        errorField,
        auditLocked,
        auditGeneration: auditGenerations.current[workspace] ?? 0,
        dirty,
        path,
        reviewTitle,
        previewStale,
        snapshotLanguageOrigin,
        restore,
        selectWorkspace,
        open,
        openFromList,
        edit,
        removeQuestion,
        write,
        run,
        downloadBackup,
        makePreview,
        retryReadback,
        reloadCurrent,
        keepEdits,
        adoptFreshDraft,
        discardRetry,
        lockAudit,
        unlockAudit,
    };
}

export type ResearchSession = ReturnType<typeof useResearchSession>;
