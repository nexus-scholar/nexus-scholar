import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, FieldLabel } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';

import type { RestoreInspection, RestoreStatus } from './api';

export type RestoreStage = 'idle' | 'inspecting' | 'ready' | 'restoring' | 'restored' | 'rejected';

export type RestoreFlow = {
    stage: RestoreStage;
    file: File | null;
    inspection: RestoreInspection | null;
    outcome: RestoreStatus | null;
    acknowledged: boolean;
    message: string;
    busy: boolean;
    setFile: (file: File | null) => void;
    setAcknowledged: (value: boolean) => void;
    inspect: () => void;
    confirm: () => void;
    reset: () => void;
};

export function RestoredBanner({ flow }: { flow: RestoreFlow }) {
    if (flow.stage !== 'restored' || !flow.outcome) return null;
    return (
        <Alert role="status">
            <AlertTitle>Restored and verified.</AlertTitle>
            <AlertDescription>
                This workspace is now owned by this device as an independent copy.{' '}
                {flow.outcome.recovery
                    ? 'The previous damaged catalog entry was repointed to the verified copy.'
                    : ''}{' '}
                Opened {flow.outcome.workspace.name}.
            </AlertDescription>
        </Alert>
    );
}

export default function RestorePanel({ flow }: { flow: RestoreFlow }) {
    return (
        <div className="mt-6 flex max-w-xl flex-col gap-3 border-t border-border pt-4">
            <div>
                <h3 className="font-semibold tracking-tight">Restore from backup</h3>
                <p className="mt-1 text-sm text-muted-foreground">
                    Move a verified workspace from another Nexus installation. Restoring creates an independent local
                    copy and grants this device ownership; it does not change the original installation.
                </p>
            </div>
            {flow.stage === 'idle' && (
                <div className="flex flex-col gap-2">
                    <Field>
                        <FieldLabel htmlFor="restore-backup-file">Workspace backup file</FieldLabel>
                        <Input
                            id="restore-backup-file"
                            type="file"
                            accept=".zip,application/zip"
                            disabled={flow.busy}
                            onChange={(e) => flow.setFile(e.target.files?.[0] ?? null)}
                        />
                    </Field>
                    <div>
                        <Button disabled={!flow.file || flow.busy} onClick={flow.inspect}>
                            Inspect backup
                        </Button>
                    </div>
                    <Alert>
                        <AlertDescription>
                            The package contains private research data and the workspace&apos;s audit history. Only
                            inspect backups you trust.
                        </AlertDescription>
                    </Alert>
                </div>
            )}
            {flow.stage === 'inspecting' && (
                <Alert role="status">
                    <AlertDescription className="flex items-center gap-2">
                        <Spinner />
                        Inspecting the package, checksums, schema, audit chain and protocol bindings…
                    </AlertDescription>
                </Alert>
            )}
            {flow.stage === 'ready' && flow.inspection && (
                <div className="flex flex-col gap-3 rounded-xl bg-muted/50 p-4">
                    <p>
                        <Badge>✓ Package inspected and verified</Badge>
                    </p>
                    <dl className="grid gap-2 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                        <dt className="text-muted-foreground">Workspace</dt>
                        <dd className="min-w-0 break-words">{flow.inspection.workspace_name}</dd>
                        <dt className="text-muted-foreground">Workspace ID</dt>
                        <dd className="min-w-0 font-mono text-xs break-all">{flow.inspection.workspace_id}</dd>
                        <dt className="text-muted-foreground">Snapshot</dt>
                        <dd>{new Date(flow.inspection.snapshot_at).toLocaleString()}</dd>
                        <dt className="text-muted-foreground">Historical owner</dt>
                        <dd className="min-w-0 font-mono text-xs break-all">
                            {flow.inspection.created_by_actor}
                        </dd>
                        <dt className="text-muted-foreground">Access granted</dt>
                        <dd className="min-w-0 break-words">{flow.inspection.access_granted_label}</dd>
                        <dt className="text-muted-foreground">Audit tail</dt>
                        <dd>Sequence {flow.inspection.audit_tail_sequence}</dd>
                    </dl>
                    {flow.inspection.recovery && (
                        <Alert>
                            <AlertDescription>
                                A matching unavailable workspace exists on this device. Its damaged files will be
                                preserved, and the catalog will point to the verified restored copy.
                            </AlertDescription>
                        </Alert>
                    )}
                    <Field orientation="horizontal" className="items-start">
                        <Checkbox
                            id="restore-acknowledged"
                            checked={flow.acknowledged}
                            disabled={flow.busy}
                            onCheckedChange={(checked) => flow.setAcknowledged(checked)}
                        />
                        <FieldLabel htmlFor="restore-acknowledged" className="font-normal">
                            Restore and take local ownership of this independent copy.
                        </FieldLabel>
                    </Field>
                    <div className="flex flex-wrap gap-2">
                        <Button disabled={!flow.acknowledged || flow.busy} onClick={flow.confirm}>
                            Restore and take local ownership
                        </Button>
                        <Button variant="outline" disabled={flow.busy} onClick={flow.reset}>
                            Choose another file
                        </Button>
                    </div>
                </div>
            )}
            {flow.stage === 'restoring' && (
                <Alert role="status">
                    <AlertDescription className="flex items-center gap-2">
                        <Spinner />
                        Restoring, verifying the staged workspace and publishing the local ownership grant…
                    </AlertDescription>
                </Alert>
            )}
            {flow.stage === 'rejected' && (
                <Alert variant="destructive">
                    <AlertTitle>The backup was not restored.</AlertTitle>
                    <AlertDescription className="flex flex-col items-start gap-2">
                        <span className="break-words">
                            {flow.message || 'The package could not be verified.'}
                        </span>
                        <Button variant="outline" size="sm" onClick={flow.reset}>
                            Try another backup
                        </Button>
                    </AlertDescription>
                </Alert>
            )}
        </div>
    );
}
