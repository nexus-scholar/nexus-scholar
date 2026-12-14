import { useCallback, useEffect, useState } from 'react';

import type { DiscoveryRun, Problem, ReconBinding, ReconBindingInput, ReconSession } from './api';
import {
    bindReconDirection,
    distillReconSession,
    freezeReconSession,
    getReconBinding,
    getReconSession,
    listDiscoveryRuns,
} from './api';

function detail(e: unknown): Problem | undefined {
    return (e as Error & { detail?: Problem }).detail;
}

function message(e: unknown): string {
    const err = e as Error & { detail?: Problem };
    return [err.detail?.code, err.detail?.field, err.detail?.message ?? err.message].filter(Boolean).join(' · ');
}

export function useRecon({ workspace, draftID, enabled }: { workspace: string; draftID: string; enabled: boolean }) {
    const [session, setSession] = useState<ReconSession | null>(null);
    const [binding, setBinding] = useState<ReconBinding | null>(null);
    const [runs, setRuns] = useState<DiscoveryRun[] | null>(null);
    const [busy, setBusy] = useState('');
    const [error, setError] = useState('');
    const [problem, setProblem] = useState<Problem | null>(null);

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
                    setProblem(detail(e) ?? null);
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
            setProblem(null);
            try {
                setSession(await getReconSession(workspace, sessionID));
            } catch (e) {
                setProblem(detail(e) ?? null);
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
            setProblem(null);
            setBinding(null);
            try {
                setSession(
                    await freezeReconSession(workspace, {
                        draft_id: draftID,
                        draft_revision: revision,
                        discovery_run_id: runID,
                    }),
                );
            } catch (e) {
                setProblem(detail(e) ?? null);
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
            setProblem(null);
            try {
                setSession(await distillReconSession(workspace, sessionID));
            } catch (e) {
                setProblem(detail(e) ?? null);
                setError(message(e));
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    const bind = useCallback(
        async (sessionID: string, input: ReconBindingInput) => {
            setBusy('bind');
            setError('');
            setProblem(null);
            try {
                await bindReconDirection(workspace, sessionID, input);
                setBinding(await getReconBinding(workspace, sessionID));
            } catch (e) {
                setProblem(detail(e) ?? null);
                setError(message(e));
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    const loadBinding = useCallback(
        async (sessionID: string) => {
            setBusy('binding');
            setError('');
            setProblem(null);
            try {
                setBinding(await getReconBinding(workspace, sessionID));
            } catch (e) {
                setBinding(null);
                if (detail(e)?.code !== 'RESOURCE_NOT_FOUND') {
                    setProblem(detail(e) ?? null);
                    setError(message(e));
                }
            } finally {
                setBusy('');
            }
        },
        [workspace],
    );

    return { session, binding, runs, busy, error, problem, load, freeze, distill, bind, loadBinding };
}
