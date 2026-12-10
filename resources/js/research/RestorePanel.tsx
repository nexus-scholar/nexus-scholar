import type { RestoreInspection, RestoreStatus } from './api';
import { button, input, primary } from './ui';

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
        <div role="status" className="rounded-2xl bg-emerald-50 p-5 text-emerald-950 ring-1 ring-emerald-600/15">
            <strong>Restored and verified.</strong> This workspace is now owned by this device as an independent copy.{' '}
            {flow.outcome.recovery ? 'The previous damaged catalog entry was repointed to the verified copy.' : ''}{' '}
            Opened {flow.outcome.workspace.name}.
        </div>
    );
}

export default function RestorePanel({ flow }: { flow: RestoreFlow }) {
    return (
        <div className="mt-6 grid max-w-xl gap-3 border-t border-zinc-200 pt-4">
            <div>
                <h3 className="text-base font-semibold tracking-tight text-zinc-950">Restore from backup</h3>
                <p className="mt-1 text-sm text-zinc-600">
                    Move a verified workspace from another Nexus installation. Restoring creates an independent local
                    copy and grants this device ownership; it does not change the original installation.
                </p>
            </div>
            {flow.stage === 'idle' && (
                <div className="grid gap-2">
                    <label className="grid gap-1.5 text-sm font-medium text-zinc-700">
                        Workspace backup file
                        <input
                            className={input}
                            type="file"
                            accept=".zip,application/zip"
                            disabled={flow.busy}
                            onChange={(e) => flow.setFile(e.target.files?.[0] ?? null)}
                        />
                    </label>
                    <button
                        className={`${primary} justify-self-start`}
                        disabled={!flow.file || flow.busy}
                        onClick={flow.inspect}
                    >
                        Inspect backup
                    </button>
                    <p className="text-xs leading-5 text-amber-800">
                        The package contains private research data and the workspace’s audit history. Only inspect
                        backups you trust.
                    </p>
                </div>
            )}
            {flow.stage === 'inspecting' && (
                <p role="status" className="rounded-xl bg-indigo-50 p-3.5 text-sm text-indigo-900">
                    Inspecting the package, checksums, schema, audit chain and protocol bindings…
                </p>
            )}
            {flow.stage === 'ready' && flow.inspection && (
                <div className="grid gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.06]">
                    <p className="text-sm font-medium text-emerald-800">✓ Package inspected and verified</p>
                    <dl className="grid gap-2 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                        <dt className="text-zinc-600">Workspace</dt>
                        <dd className="min-w-0 break-words">{flow.inspection.workspace_name}</dd>
                        <dt className="text-zinc-600">Workspace ID</dt>
                        <dd className="min-w-0 break-all font-mono text-xs">{flow.inspection.workspace_id}</dd>
                        <dt className="text-zinc-600">Snapshot</dt>
                        <dd>{new Date(flow.inspection.snapshot_at).toLocaleString()}</dd>
                        <dt className="text-zinc-600">Historical owner</dt>
                        <dd className="min-w-0 break-all font-mono text-xs">{flow.inspection.created_by_actor}</dd>
                        <dt className="text-zinc-600">Access granted</dt>
                        <dd className="min-w-0 break-words">{flow.inspection.access_granted_label}</dd>
                        <dt className="text-zinc-600">Audit tail</dt>
                        <dd>Sequence {flow.inspection.audit_tail_sequence}</dd>
                    </dl>
                    {flow.inspection.recovery && (
                        <p className="rounded-lg bg-amber-100 p-3 text-sm text-amber-900">
                            A matching unavailable workspace exists on this device. Its damaged files will be preserved,
                            and the catalog will point to the verified restored copy.
                        </p>
                    )}
                    <label className="flex min-w-0 gap-2 text-sm">
                        <input
                            type="checkbox"
                            className="mt-0.5 size-4 shrink-0 accent-zinc-900"
                            checked={flow.acknowledged}
                            disabled={flow.busy}
                            onChange={(e) => flow.setAcknowledged(e.target.checked)}
                        />
                        <span>Restore and take local ownership of this independent copy.</span>
                    </label>
                    <div className="flex flex-wrap gap-2">
                        <button className={primary} disabled={!flow.acknowledged || flow.busy} onClick={flow.confirm}>
                            Restore and take local ownership
                        </button>
                        <button className={button} disabled={flow.busy} onClick={flow.reset}>
                            Choose another file
                        </button>
                    </div>
                </div>
            )}
            {flow.stage === 'restoring' && (
                <p role="status" className="rounded-xl bg-indigo-50 p-3.5 text-sm text-indigo-900">
                    Restoring, verifying the staged workspace and publishing the local ownership grant…
                </p>
            )}
            {flow.stage === 'rejected' && (
                <div
                    role="alert"
                    className="grid gap-2 rounded-xl bg-red-50 p-4 text-sm text-red-900 ring-1 ring-red-600/15"
                >
                    <strong>The backup was not restored.</strong>
                    <span className="break-words">{flow.message || 'The package could not be verified.'}</span>
                    <button className={`${button} justify-self-start`} onClick={flow.reset}>
                        Try another backup
                    </button>
                </div>
            )}
        </div>
    );
}
