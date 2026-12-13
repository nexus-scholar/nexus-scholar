import type { Draft, Pending, Workspace } from './api';
import { text } from './format';
import { Field, button } from './ui';

export type WorkspacePanelProps = {
    workspaces: Workspace[];
    workspace: string;
    drafts: Draft[];
    draftId?: string;
    name: string;
    busy: boolean;
    pending: Pending | null;
    dirty: boolean;
    auditLocked: boolean;
    onName: (name: string) => void;
    onCreateWorkspace: () => void;
    onCreateDraft: () => void;
    onOpenDraft: (draft: Draft) => void;
    onDownloadBackup: () => void;
};

export default function WorkspacePanel(props: WorkspacePanelProps) {
    const { workspace, drafts, draftId, name, busy, pending, dirty, auditLocked } = props;
    if (!workspace) return null;
    return (
        <div className="grid min-w-0 content-start gap-5">
            <section>
                <div className="mb-2 flex items-center justify-between gap-2">
                    <h2 className="text-xs font-semibold tracking-wide text-slate-300 uppercase">Review drafts</h2>
                </div>
                <button
                    className={`${button} w-full justify-start bg-[#f8edce] text-[#152b40] hover:bg-[#fff5da]`}
                    disabled={auditLocked || busy || !!pending || dirty}
                    onClick={props.onCreateDraft}
                >
                    New Systematic draft
                </button>
                {drafts.length === 0 ? (
                    <p className="mt-3 text-sm text-slate-300">
                        No drafts yet. Create a Systematic draft to start writing the protocol.
                    </p>
                ) : (
                    <ul className="mt-3 grid gap-1">
                        {drafts.map((d) => (
                            <li key={d.id} className="min-w-0">
                                <button
                                    disabled={busy || !!pending}
                                    className={`w-full min-w-0 rounded-lg px-3 py-2.5 text-left text-sm text-slate-100 hover:bg-[#243e55] disabled:opacity-50 ${draftId === d.id ? 'bg-[#243e55] font-semibold ring-1 ring-[#405369]' : ''}`}
                                    aria-current={draftId === d.id ? 'page' : undefined}
                                    onClick={() => props.onOpenDraft(d)}
                                >
                                    <span className="line-clamp-2 break-words">
                                        {text(d.snapshot.intent.title) || 'Untitled draft'}
                                    </span>
                                    <small className="mt-1 block font-normal text-slate-300">
                                        {d.state === 'confirmed' ? 'Approved' : 'Draft'} · Revision {d.revision}
                                    </small>
                                </button>
                            </li>
                        ))}
                    </ul>
                )}
            </section>
            <details className="border-t border-slate-600 pt-3">
                <summary className="cursor-pointer rounded-md px-1 py-2 text-sm font-medium text-slate-200">
                    Create another workspace
                </summary>
                <div className="mt-2 grid gap-2 rounded-lg bg-white p-3">
                    <Field label="New workspace name" value={name} onChange={props.onName} />
                    <button
                        className={button}
                        disabled={!name.trim() || dirty || busy || !!pending}
                        onClick={props.onCreateWorkspace}
                    >
                        Create workspace
                    </button>
                </div>
            </details>
            <section className="grid gap-2 border-t border-slate-600 pt-3">
                <h2 className="px-1 text-sm font-medium text-slate-100">Workspace recovery</h2>
                <p className="px-1 text-xs leading-5 text-slate-300">
                    A backup includes this workspace’s protocols, drafts, approvals and audit history. It contains
                    private research data. This device’s catalog, local sessions and credentials are not included.
                </p>
                <button
                    className={`${button} justify-start bg-white ring-1 ring-inset ring-zinc-950/10`}
                    disabled={busy || !!pending}
                    onClick={props.onDownloadBackup}
                >
                    Download workspace backup
                </button>
            </section>
        </div>
    );
}
