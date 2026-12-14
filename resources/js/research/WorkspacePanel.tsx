import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';

import type { Draft, Pending, Workspace } from './api';
import { text } from './format';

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

function NewWorkspaceForm({
    name,
    busy,
    pending,
    dirty,
    onName,
    onCreateWorkspace,
}: {
    name: string;
    busy: boolean;
    pending: Pending | null;
    dirty: boolean;
    onName: (name: string) => void;
    onCreateWorkspace: () => void;
}) {
    return (
        <div className="flex flex-col gap-2">
            <Field>
                <FieldLabel htmlFor="new-workspace-name">New workspace name</FieldLabel>
                <Input id="new-workspace-name" value={name} onChange={(e) => onName(e.target.value)} />
            </Field>
            <Button disabled={!name.trim() || dirty || busy || !!pending} onClick={onCreateWorkspace}>
                Create workspace
            </Button>
        </div>
    );
}

export default function WorkspacePanel(props: WorkspacePanelProps) {
    const { workspace, drafts, draftId, name, busy, pending, dirty, auditLocked } = props;
    if (!workspace) {
        return (
            <div className="flex min-w-0 flex-col content-start gap-5">
                <section className="flex flex-col gap-2">
                    <h2 className="text-xs font-semibold tracking-wide uppercase text-muted-foreground">Workspaces</h2>
                    <p className="text-sm text-muted-foreground">Create a workspace to start a review.</p>
                    <NewWorkspaceForm
                        name={name}
                        busy={busy}
                        pending={pending}
                        dirty={dirty}
                        onName={props.onName}
                        onCreateWorkspace={props.onCreateWorkspace}
                    />
                </section>
            </div>
        );
    }
    return (
        <div className="flex min-w-0 flex-col content-start gap-5">
            <section className="flex flex-col gap-2">
                <h2 className="text-xs font-semibold tracking-wide uppercase text-muted-foreground">Review drafts</h2>
                <Button
                    className="w-full justify-start"
                    disabled={auditLocked || busy || !!pending || dirty}
                    onClick={props.onCreateDraft}
                >
                    New Systematic draft
                </Button>
                {drafts.length === 0 ? (
                    <p className="text-sm text-muted-foreground">
                        No drafts yet. Create a Systematic draft to start writing the protocol.
                    </p>
                ) : (
                    <ul className="flex flex-col gap-1">
                        {drafts.map((d) => (
                            <li key={d.id} className="min-w-0">
                                <Button
                                    variant={draftId === d.id ? 'secondary' : 'ghost'}
                                    disabled={busy || !!pending}
                                    className="h-auto w-full min-w-0 flex-col items-start gap-1.5 px-3 py-2.5 text-left whitespace-normal"
                                    aria-current={draftId === d.id ? 'page' : undefined}
                                    onClick={() => props.onOpenDraft(d)}
                                >
                                    <span className="line-clamp-2 break-words">
                                        {text(d.snapshot.intent.title) || 'Untitled draft'}
                                    </span>
                                    <span className="flex flex-wrap items-center gap-2 text-xs font-normal text-muted-foreground">
                                        <Badge variant={d.state === 'confirmed' ? 'default' : 'outline'}>
                                            {d.state === 'confirmed' ? 'Approved' : 'Draft'}
                                        </Badge>
                                        Revision {d.revision}
                                    </span>
                                </Button>
                            </li>
                        ))}
                    </ul>
                )}
            </section>
            <details className="border-t border-border pt-3">
                <summary className="cursor-pointer rounded-md px-1 py-2 text-sm font-medium">
                    Create another workspace
                </summary>
                <div className="mt-2 flex flex-col gap-2 rounded-lg bg-card p-3 text-card-foreground">
                    <NewWorkspaceForm
                        name={name}
                        busy={busy}
                        pending={pending}
                        dirty={dirty}
                        onName={props.onName}
                        onCreateWorkspace={props.onCreateWorkspace}
                    />
                </div>
            </details>
            <section className="flex flex-col gap-2 border-t border-border pt-3">
                <h2 className="px-1 text-sm font-medium">Workspace recovery</h2>
                <p className="px-1 text-xs leading-5 text-muted-foreground">
                    A backup includes this workspace&apos;s protocols, drafts, approvals and audit history. It contains
                    private research data. This device&apos;s catalog, local sessions and credentials are not included.
                </p>
                <Button
                    variant="outline"
                    className="justify-start"
                    disabled={busy || !!pending}
                    onClick={props.onDownloadBackup}
                >
                    Download workspace backup
                </Button>
            </section>
        </div>
    );
}
