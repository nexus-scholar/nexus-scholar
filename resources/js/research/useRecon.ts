import { useCallback, useEffect, useState } from 'react';

import type { DiscoveryRun, Problem, ReconSession } from './api';
import { distillReconSession, freezeReconSession, getReconSession, listDiscoveryRuns } from './api';

function message(e: unknown): string {
    const err = e as Error & { detail?: Problem };
    return [err.detail?.code, err.detail?.field, err.detail?.message ?? err.message].filter(Boolean).join(' · ');
}

export function useRecon({ workspace, draftID, enabled }: { workspace: string; draftID: string; enabled: boolean }) {
    const [session, setSession] = useState<ReconSession | null>(null);
    const [runs, setRuns] = useState<DiscoveryRun[] | null>(null);
    const [busy, setBusy] = useState('');
    const [error, setError] = useState('');

    useEffect(() => {
        if (!enabled || !workspace || !draftID) return;
        let cancelled = false;
        setRuns(null);
        void (async () => {
            try {
                const list = await listDiscoveryRuns(workspace, draftID);
                if (!cancelled) setRuns(list.items);
            } catch (e) {
                if (!cancelled) {
                    setRuns([]);
                    setError(message(e));
                }
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [enabled, workspace, draftID]);

    const load = useCallback(
        async (sessionID: string) => {
            setBusy('load');
            setError('');
            try {
                setSession(await getReconSession(workspace, sessionID));
            } catch (e) {
                setError(message(e));
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    const freeze = useCallback(
        async (draftID: string, revision: number, runID: string) => {
            setBusy('freeze');
            setError('');
            try {
                setSession(
                    await freezeReconSession(workspace, {
                        draft_id: draftID,
                        draft_revision: revision,
                        discovery_run_id: runID,
                    }),
                );
            } catch (e) {
                setError(message(e));
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    const distill = useCallback(
        async (sessionID: string) => {
            setBusy('distill');
            setError('');
            try {
                setSession(await distillReconSession(workspace, sessionID));
            } catch (e) {
                setError(message(e));
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    return { session, runs, busy, error, load, freeze, distill };
}
