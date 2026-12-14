import { useCallback, useEffect, useRef, useState } from 'react';

import type { ChaseCandidatePage, ChaseEdgePage, ChaseInput, ChaseRun, DiscoveryProvider, Problem } from './api';
import {
    cancelChase,
    chaseCandidates,
    chaseEdges,
    getChase,
    listChases,
    listDiscoveryProviders,
    startChase,
} from './api';

const POLL_MS = 1500;
const MAX_POLL_MS = 15000;
const MAX_POLL_FAILURES = 5;
const PAGE_SIZE = 100;

export function isChaseTerminal(status: string): boolean {
    return status !== 'running';
}

// 2 s, 4 s, 8 s, capped at 15 s after repeated poll failures.
function pollDelay(failures: number): number {
    if (failures <= 0) return POLL_MS;
    return Math.min(2000 * 2 ** (failures - 1), MAX_POLL_MS);
}

export function normalizeChaseDOI(raw: string): string {
    let doi = raw.trim().toLowerCase();
    for (const prefix of ['https://doi.org/', 'http://doi.org/', 'https://dx.doi.org/', 'http://dx.doi.org/', 'doi:']) {
        if (doi.startsWith(prefix)) doi = doi.slice(prefix.length);
    }
    return doi.trim();
}

// One DOI per line, normalized and deduplicated in first-seen order.
export function parseChaseSeeds(value: string): { doi: string }[] {
    const seen = new Set<string>();
    const seeds: { doi: string }[] = [];
    for (const line of value.split('\n')) {
        const doi = normalizeChaseDOI(line);
        if (!doi || seen.has(doi)) continue;
        seen.add(doi);
        seeds.push({ doi });
    }
    return seeds;
}

export function validateChaseOptions(input: {
    fromYear: string;
    toYear: string;
    perLegCap: string;
    limit: string;
    pageSize: string;
}): Record<string, string> {
    const errors: Record<string, string> = {};
    const numbers = [
        [input.perLegCap, 'chase-per-leg-cap'],
        [input.limit, 'chase-limit'],
        [input.pageSize, 'chase-page-size'],
    ] as const;
    for (const [value, key] of numbers) {
        const trimmed = value.trim();
        if (!trimmed) continue;
        if (!/^\d+$/.test(trimmed) || Number(trimmed) <= 0) errors[key] = 'Enter a positive whole number.';
    }
    const from = input.fromYear.trim();
    const to = input.toYear.trim();
    for (const [value, key] of [
        [from, 'chase-from-year'],
        [to, 'chase-to-year'],
    ] as const) {
        if (!value) continue;
        if (!/^\d+$/.test(value) || Number(value) < 1800 || Number(value) > 2100) {
            errors[key] = 'Enter a year between 1800 and 2100.';
        }
    }
    if (!errors['chase-from-year'] && !errors['chase-to-year'] && from && to && Number(from) > Number(to)) {
        errors['chase-from-year'] = 'From year must not be after to year.';
    }
    return errors;
}

function detail(e: unknown): Problem | undefined {
    return (e as Error & { detail?: Problem }).detail;
}

function message(e: unknown): string {
    const err = e as Error & { detail?: Problem };
    return [err.detail?.code, err.detail?.field, err.detail?.message ?? err.message].filter(Boolean).join(' · ');
}

export function useChase({ workspace, scopeID, enabled }: { workspace: string; scopeID: string; enabled: boolean }) {
    const [providers, setProviders] = useState<DiscoveryProvider[]>([]);
    const [run, setRun] = useState<ChaseRun | null>(null);
    const [runs, setRuns] = useState<ChaseRun[]>([]);
    const [candidates, setCandidates] = useState<ChaseCandidatePage | null>(null);
    const [edges, setEdges] = useState<ChaseEdgePage | null>(null);
    const [busy, setBusy] = useState('');
    const [error, setError] = useState('');
    const [problem, setProblem] = useState<Problem | null>(null);
    const [notice, setNotice] = useState('');
    const [pollStopped, setPollStopped] = useState(false);
    const [pollEpoch, setPollEpoch] = useState(0);
    const startKey = useRef(crypto.randomUUID());

    const fail = useCallback((e: unknown) => {
        setProblem(detail(e) ?? null);
        setError(message(e));
    }, []);

    const clear = useCallback(() => {
        setError('');
        setProblem(null);
        setNotice('');
    }, []);

    useEffect(() => {
        if (!enabled || !workspace) return;
        let cancelled = false;
        void (async () => {
            try {
                const list = await listDiscoveryProviders(workspace);
                if (!cancelled) setProviders(list.items);
            } catch (e) {
                if (!cancelled) fail(e);
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [enabled, workspace, fail]);

    const loadHistory = useCallback(async (): Promise<ChaseRun[]> => {
        if (!enabled || !scopeID) return [];
        try {
            const list = await listChases(workspace, scopeID);
            setRuns(list.items);
            return list.items;
        } catch (e) {
            fail(e);
            return [];
        }
    }, [enabled, workspace, scopeID, fail]);

    const loadCandidates = useCallback(
        async (id: string, offset = 0) => {
            try {
                setCandidates(await chaseCandidates(workspace, id, offset, PAGE_SIZE));
            } catch (e) {
                fail(e);
            }
        },
        [workspace, fail],
    );

    const loadEdges = useCallback(
        async (id: string, offset = 0) => {
            try {
                setEdges(await chaseEdges(workspace, id, offset, PAGE_SIZE));
            } catch (e) {
                fail(e);
            }
        },
        [workspace, fail],
    );

    const loadContent = useCallback(
        (id: string) => {
            void loadCandidates(id);
            void loadEdges(id);
        },
        [loadCandidates, loadEdges],
    );

    useEffect(() => {
        if (!enabled || !scopeID) return;
        let cancelled = false;
        setRun(null);
        setCandidates(null);
        setEdges(null);
        setPollStopped(false);
        clear();
        startKey.current = crypto.randomUUID();
        void (async () => {
            const items = await loadHistory();
            if (cancelled) return;
            const active = items.find((x) => x.status === 'running') ?? items.find((x) => x.status === 'interrupted');
            if (!active) return;
            try {
                const full = await getChase(workspace, active.id, false);
                if (!cancelled) setRun(full);
            } catch (e) {
                if (!cancelled) fail(e);
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [enabled, scopeID, workspace, loadHistory, clear, fail]);

    const runId = run?.id ?? '';
    const runStatus = run?.status ?? '';
    useEffect(() => {
        if (!enabled || !runId || runStatus !== 'running') return;
        let cancelled = false;
        let timer = 0;
        let failures = 0;
        const poll = async () => {
            if (cancelled) return;
            if (document.visibilityState === 'hidden') {
                timer = window.setTimeout(poll, POLL_MS);
                return;
            }
            try {
                const fresh = await getChase(workspace, runId, false);
                if (cancelled) return;
                failures = 0;
                setRun(fresh);
                if (isChaseTerminal(fresh.status)) {
                    loadContent(runId);
                    void loadHistory();
                    return;
                }
            } catch (e) {
                failures += 1;
                if (!cancelled && failures >= MAX_POLL_FAILURES) {
                    setPollStopped(true);
                    fail(e);
                    return;
                }
            }
            timer = window.setTimeout(poll, pollDelay(failures));
        };
        timer = window.setTimeout(poll, POLL_MS);
        return () => {
            cancelled = true;
            window.clearTimeout(timer);
        };
    }, [enabled, runId, runStatus, pollEpoch, workspace, fail, loadHistory, loadContent]);

    const start = useCallback(
        async (input: ChaseInput) => {
            if (!enabled || input.seeds.length === 0) return;
            setBusy('start');
            clear();
            setCandidates(null);
            setEdges(null);
            setPollStopped(false);
            try {
                const started = await startChase(workspace, input, startKey.current);
                startKey.current = crypto.randomUUID();
                setRun(started);
                if (started.replayed) setNotice('Replayed the existing chase for this request.');
                if (isChaseTerminal(started.status)) loadContent(started.id);
                void loadHistory();
            } catch (e) {
                fail(e);
            } finally {
                setBusy('');
            }
        },
        [enabled, workspace, clear, fail, loadContent, loadHistory],
    );

    const cancel = useCallback(async () => {
        if (!run) return;
        setBusy('cancel');
        clear();
        try {
            setRun(await cancelChase(workspace, run.id));
            void loadHistory();
        } catch (e) {
            fail(e);
        } finally {
            setBusy('');
        }
    }, [run, workspace, clear, fail, loadHistory]);

    const load = useCallback(
        async (id: string) => {
            setBusy('open');
            clear();
            setCandidates(null);
            setEdges(null);
            setPollStopped(false);
            try {
                const full = await getChase(workspace, id, false);
                setRun(full);
                if (isChaseTerminal(full.status)) loadContent(id);
            } catch (e) {
                fail(e);
            } finally {
                setBusy('');
            }
        },
        [workspace, clear, fail, loadContent],
    );

    const pageCandidates = useCallback(
        (offset: number) => {
            if (run) void loadCandidates(run.id, offset);
        },
        [run, loadCandidates],
    );

    const pageEdges = useCallback(
        (offset: number) => {
            if (run) void loadEdges(run.id, offset);
        },
        [run, loadEdges],
    );

    const reset = useCallback(() => {
        setRun(null);
        setCandidates(null);
        setEdges(null);
        setPollStopped(false);
        clear();
    }, [clear]);

    const retry = useCallback(() => {
        setPollStopped(false);
        setPollEpoch((n) => n + 1);
    }, []);

    return {
        providers,
        run,
        runs,
        candidates,
        edges,
        busy,
        error,
        problem,
        notice,
        pollStopped,
        start,
        cancel,
        load,
        pageCandidates,
        pageEdges,
        reloadHistory: loadHistory,
        retry,
        reset,
    };
}
