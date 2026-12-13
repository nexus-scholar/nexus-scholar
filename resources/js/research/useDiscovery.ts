import { useCallback, useEffect, useRef, useState } from 'react';

import type {
    CorpusSource,
    DiscoveryOptions,
    DiscoveryPlanView,
    DiscoveryProvider,
    DiscoveryQuery,
    DiscoveryRecordPage,
    DiscoveryRun,
} from './api';
import {
    cancelDiscovery,
    discoveryRecords,
    getDiscoveryRun,
    handOffDiscoveryRun,
    listDiscoveryProviders,
    listDiscoveryRuns,
    planDiscovery,
    startDiscovery,
} from './api';

const POLL_MS = 1500;
const MAX_POLL_MS = 15000;
const MAX_POLL_FAILURES = 5;
const RECORD_PAGE_SIZE = 100;
const MAX_CONCEPTS = 25;
const MAX_TERMS = 25;
const MAX_TERM_RUNES = 500;

type DiscoveryError = Error & { detail?: { code?: string; field?: string; message?: string } };

export function isTerminal(status: string): boolean {
    return status !== 'running';
}

// 2 s, 4 s, 8 s, capped at 15 s after repeated poll failures.
export function nextPollDelay(failures: number): number {
    if (failures <= 0) return POLL_MS;
    return Math.min(2000 * 2 ** (failures - 1), MAX_POLL_MS);
}

// record_count includes duplicates; the unique number is derived, always label it as such.
export function uniqueRecordCount(run: DiscoveryRun): number {
    return Math.max(run.record_count - run.duplicate_count, 0);
}

// Maps a server field path such as query.concepts[0].terms[1] to the input that owns it.
export function discoveryFieldKey(field: string): string {
    if (!field) return '';
    const concept = /^query\.concepts\[(\d+)\]/.exec(field);
    if (concept) return `discovery-concept-${concept[1]}-terms`;
    if (field.startsWith('query.')) return 'discovery-query';
    if (field === 'providers') return 'discovery-providers';
    if (field === 'limit') return 'discovery-limit';
    if (field === 'page_size') return 'discovery-page-size';
    if (field === 'purpose' || field.startsWith('scope.')) return 'discovery-scope';
    return '';
}

export function validateQuery(query: DiscoveryQuery): Record<string, string> {
    const errors: Record<string, string> = {};
    const concepts = query.concepts ?? [];
    if (concepts.length > MAX_CONCEPTS) errors['discovery-query'] = `At most ${MAX_CONCEPTS} concepts.`;
    concepts.forEach((concept, i) => {
        if ((concept.terms ?? []).length > MAX_TERMS) {
            errors[`discovery-concept-${i}-terms`] = `At most ${MAX_TERMS} terms.`;
        }
        (concept.terms ?? []).forEach((term) => {
            if ([...term].length > MAX_TERM_RUNES) {
                errors[`discovery-concept-${i}-terms`] = `Each term is at most ${MAX_TERM_RUNES} characters.`;
            }
        });
    });
    return errors;
}

export function validateOptions(limit: string, pageSize: string): Record<string, string> {
    const errors: Record<string, string> = {};
    for (const [value, key] of [
        [limit, 'discovery-limit'],
        [pageSize, 'discovery-page-size'],
    ] as const) {
        const trimmed = value.trim();
        if (!trimmed) continue;
        if (!/^\d+$/.test(trimmed) || Number(trimmed) <= 0) errors[key] = 'Enter a positive whole number.';
    }
    return errors;
}

export function useDiscovery({
    workspace,
    reviewId,
    enabled,
}: {
    workspace: string;
    reviewId: string;
    enabled: boolean;
}) {
    const [providers, setProviders] = useState<DiscoveryProvider[]>([]);
    const [live, setLive] = useState(false);
    const [selected, setSelected] = useState<string[]>([]);
    const [editedQuery, setEditedQuery] = useState<DiscoveryQuery | null>(null);
    const [limit, setLimit] = useState('');
    const [pageSize, setPageSize] = useState('');
    const [plan, setPlan] = useState<DiscoveryPlanView | null>(null);
    const [run, setRun] = useState<DiscoveryRun | null>(null);
    const [runs, setRuns] = useState<DiscoveryRun[]>([]);
    const [records, setRecords] = useState<DiscoveryRecordPage | null>(null);
    const [staged, setStaged] = useState<(CorpusSource & { discovery_run_id?: string }) | null>(null);
    const [label, setLabel] = useState('Harvest');
    const [busy, setBusy] = useState('');
    const [error, setError] = useState('');
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
    const [notice, setNotice] = useState('');
    const [pollStopped, setPollStopped] = useState(false);
    const [pollEpoch, setPollEpoch] = useState(0);
    const runKey = useRef(crypto.randomUUID());
    const handoffKey = useRef('');

    const fail = useCallback((e: unknown) => {
        const err = e as DiscoveryError;
        const target = discoveryFieldKey(err.detail?.field ?? '');
        const message = err.detail?.message ?? err.message;
        if (target) setFieldErrors((current) => ({ ...current, [target]: message }));
        else setError(message);
    }, []);

    const options = useCallback(
        (): DiscoveryOptions => ({
            scope: { kind: 'review', id: reviewId },
            purpose: 'harvest',
            ...(selected.length ? { providers: selected } : {}),
            ...(editedQuery ? { query: editedQuery } : {}),
            ...(limit.trim() ? { limit: Number(limit) } : {}),
            ...(pageSize.trim() ? { page_size: Number(pageSize) } : {}),
        }),
        [reviewId, selected, editedQuery, limit, pageSize],
    );

    useEffect(() => {
        if (!enabled || !workspace) return;
        let cancelled = false;
        void (async () => {
            try {
                const list = await listDiscoveryProviders(workspace);
                if (cancelled) return;
                setProviders(list.items);
                setLive(list.live);
                setSelected(list.items.filter((p) => p.available).map((p) => p.key));
            } catch (e) {
                if (!cancelled) fail(e);
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [enabled, workspace, fail]);

    const loadHistory = useCallback(async (): Promise<DiscoveryRun[]> => {
        if (!enabled) return [];
        try {
            const list = await listDiscoveryRuns(workspace, reviewId);
            setRuns(list.items);
            return list.items;
        } catch (e) {
            fail(e);
            return [];
        }
    }, [enabled, workspace, reviewId, fail]);

    useEffect(() => {
        if (!enabled) return;
        let cancelled = false;
        void (async () => {
            const items = await loadHistory();
            if (cancelled) return;
            const active =
                items.find((x) => x.status === 'running') ?? items.find((x) => x.status === 'interrupted');
            if (!active) return;
            try {
                const full = await getDiscoveryRun(workspace, active.id, false);
                if (!cancelled) setRun(full);
            } catch (e) {
                if (!cancelled) fail(e);
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [enabled, workspace, loadHistory, fail]);

    const loadRecords = useCallback(
        async (id: string, offset = 0) => {
            try {
                setRecords(await discoveryRecords(workspace, id, offset, RECORD_PAGE_SIZE));
            } catch (e) {
                fail(e);
            }
        },
        [workspace, fail],
    );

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
                const fresh = await getDiscoveryRun(workspace, runId, false);
                if (cancelled) return;
                failures = 0;
                setRun(fresh);
                if (isTerminal(fresh.status)) {
                    void loadRecords(runId);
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
            timer = window.setTimeout(poll, nextPollDelay(failures));
        };
        timer = window.setTimeout(poll, POLL_MS);
        return () => {
            cancelled = true;
            window.clearTimeout(timer);
        };
    }, [enabled, runId, runStatus, pollEpoch, workspace, fail, loadHistory, loadRecords]);

    const change = useCallback((apply: () => void) => {
        apply();
        setPlan(null);
        setError('');
        setFieldErrors({});
        setNotice('');
        runKey.current = crypto.randomUUID();
    }, []);

    const toggleProvider = useCallback(
        (provider: string) => {
            change(() =>
                setSelected((current) =>
                    current.includes(provider) ? current.filter((x) => x !== provider) : [...current, provider],
                ),
            );
        },
        [change],
    );

    const editQuery = useCallback(
        (query: DiscoveryQuery | null) => {
            change(() => setEditedQuery(query));
        },
        [change],
    );

    const setLimitValue = useCallback(
        (value: string) => {
            change(() => setLimit(value));
        },
        [change],
    );

    const setPageSizeValue = useCallback(
        (value: string) => {
            change(() => setPageSize(value));
        },
        [change],
    );

    const setLabelValue = useCallback((value: string) => {
        setLabel(value);
        handoffKey.current = '';
    }, []);

    const previewPlan = useCallback(async () => {
        const errors = { ...(editedQuery ? validateQuery(editedQuery) : {}), ...validateOptions(limit, pageSize) };
        if (Object.keys(errors).length > 0) {
            setFieldErrors(errors);
            return;
        }
        setBusy('plan');
        setError('');
        setFieldErrors({});
        setNotice('');
        try {
            setPlan(await planDiscovery(workspace, options()));
        } catch (e) {
            fail(e);
        } finally {
            setBusy('');
        }
    }, [workspace, options, editedQuery, limit, pageSize, fail]);

    const runSearch = useCallback(async () => {
        if (!plan) return;
        setBusy('run');
        setError('');
        setFieldErrors({});
        setNotice('');
        setRecords(null);
        setStaged(null);
        setPollStopped(false);
        handoffKey.current = '';
        try {
            const started = await startDiscovery(workspace, options(), runKey.current);
            runKey.current = crypto.randomUUID();
            setRun(started);
            if (isTerminal(started.status)) void loadRecords(started.id);
            void loadHistory();
        } catch (e) {
            fail(e);
        } finally {
            setBusy('');
        }
    }, [plan, workspace, options, fail, loadHistory, loadRecords]);

    const cancelRun = useCallback(async () => {
        if (!run) return;
        setBusy('cancel');
        setError('');
        try {
            setRun(await cancelDiscovery(workspace, run.id));
            void loadHistory();
        } catch (e) {
            fail(e);
        } finally {
            setBusy('');
        }
    }, [run, workspace, fail, loadHistory]);

    const openRun = useCallback(
        async (id: string) => {
            setBusy('open');
            setError('');
            setRecords(null);
            setStaged(null);
            setPollStopped(false);
            handoffKey.current = '';
            try {
                const full = await getDiscoveryRun(workspace, id, false);
                setRun(full);
                if (isTerminal(full.status)) void loadRecords(id);
            } catch (e) {
                fail(e);
            } finally {
                setBusy('');
            }
        },
        [workspace, fail, loadRecords],
    );

    const handOff = useCallback(async (): Promise<string> => {
        if (!run || !label.trim()) return '';
        if (!handoffKey.current) handoffKey.current = crypto.randomUUID();
        setBusy('handoff');
        setError('');
        setNotice('');
        try {
            const source = await handOffDiscoveryRun(
                workspace,
                reviewId,
                run.id,
                label.trim(),
                handoffKey.current,
            );
            handoffKey.current = '';
            setStaged(source);
            setNotice(`Staged ${source.record_count} records in Corpus. Accept the corpus to freeze them.`);
            void loadHistory();
            return source.id;
        } catch (e) {
            fail(e);
            return '';
        } finally {
            setBusy('');
        }
    }, [run, label, workspace, reviewId, fail, loadHistory]);

    const reset = useCallback(() => {
        setRun(null);
        setRecords(null);
        setStaged(null);
        setPlan(null);
        setError('');
        setFieldErrors({});
        setNotice('');
        setPollStopped(false);
        handoffKey.current = '';
    }, []);

    const retry = useCallback(() => {
        setPollStopped(false);
        setPollEpoch((n) => n + 1);
    }, []);

    const pageRecords = useCallback(
        (offset: number) => {
            if (run) void loadRecords(run.id, offset);
        },
        [run, loadRecords],
    );

    return {
        providers,
        live,
        selected,
        editedQuery,
        limit,
        pageSize,
        plan,
        run,
        runs,
        records,
        staged,
        label,
        busy,
        error,
        fieldErrors,
        notice,
        pollStopped,
        toggleProvider,
        editQuery,
        setLimitValue,
        setPageSizeValue,
        setLabelValue,
        previewPlan,
        runSearch,
        cancelRun,
        openRun,
        handOff,
        pageRecords,
        reloadHistory: loadHistory,
        retry,
        reset,
    };
}
