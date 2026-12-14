import { useEffect, useRef, useState } from 'react';
import { Info } from 'lucide-react';

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Field, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';

import type {
    AIStatus,
    AssistanceReceipt,
    AssistanceRun,
    AssessedProposal,
    Draft,
    ProposalValue,
    Snapshot,
} from './api';
import { base, getSettings, renderAssistancePrompt, request } from './api';

type Choice = 'accept' | 'edit' | 'dismiss';

const applyStoragePrefix = 'nexus-research-assistance-apply:';
const createStoragePrefix = 'nexus-research-assistance-create:';
const importStoragePrefix = 'nexus-research-assistance-import:';
// Mirrors workspace.ImportEvidenceID: the only evidence ID the server
// puts on an import request, so the copied prompt lists the same ID and
// citations validate when the response is pasted back.
const IMPORT_EVIDENCE_ID = 'ev-brief-1';
const TERMINAL = ['succeeded', 'failed', 'cancelled'];

const fieldLabels: Record<string, string> = {
    title: 'Title',
    research_questions: 'Research questions',
    inclusion_criteria: 'Inclusion criteria',
    exclusion_criteria: 'Exclusion criteria',
    core_concepts: 'Search concepts',
    language_scope: 'Language scope',
};

const operationLabels: Record<string, string> = {
    set_title: 'Set title',
    set_question: 'Revise question',
    add_question: 'Add question',
    set_inclusion_criterion: 'Revise inclusion criterion',
    add_inclusion_criterion: 'Add inclusion criterion',
    set_exclusion_criterion: 'Revise exclusion criterion',
    add_exclusion_criterion: 'Add exclusion criterion',
    add_concept: 'Add concept',
    replace_concept: 'Replace concept',
    add_concept_term: 'Add search term',
    set_language_scope: 'Set language scope',
};

function lines(values?: string[] | null): string {
    return (values ?? []).filter((v) => v?.trim()).join('\n');
}

function languageText(scope?: { mode: string; languages?: string[] }): string {
    if (!scope) return 'Not set (template default)';
    if (scope.mode === 'unrestricted') return 'No language restriction (unrestricted)';
    return `Restricted: ${(scope.languages ?? []).join(', ') || '(no languages listed)'}`;
}

function currentValue(p: AssessedProposal, snapshot: Snapshot): string {
    const intent = snapshot.intent;
    switch (p.target.field) {
        case 'title':
            return typeof intent.title === 'string' && intent.title ? intent.title : '(no title yet)';
        case 'research_questions': {
            const q = (intent.research_questions ?? []).find((x) => x.row_id === p.target.row_id);
            return q ? q.text || '(empty question)' : '(question not in current draft)';
        }
        case 'inclusion_criteria':
        case 'exclusion_criteria': {
            const list = intent[p.target.field] ?? [];
            const c = p.target.index === undefined ? undefined : list[p.target.index];
            return c?.criterion || `(no ${fieldLabels[p.target.field]} at this position)`;
        }
        case 'core_concepts': {
            const list = intent.core_concepts ?? [];
            const c = p.target.index === undefined ? undefined : list[p.target.index];
            if (!c) return p.operation === 'add_concept' ? '(new concept — none yet)' : '(no concept at this position)';
            const syn = lines(c.synonyms);
            return syn
                ? `${c.concept ?? ''}\nSynonyms: ${syn.split('\n').join(', ')}`
                : (c.concept ?? '(empty concept)');
        }
        case 'language_scope':
            return languageText(intent.language_scope);
        default:
            return '—';
    }
}

function suggestedValue(p: AssessedProposal): string {
    const v = p.value;
    switch (p.operation) {
        case 'add_concept_term':
            return v.term ?? '';
        case 'set_title':
            return v.title ?? '';
        case 'set_question':
        case 'add_question':
            return v.question?.text ?? '';
        case 'set_inclusion_criterion':
        case 'add_inclusion_criterion':
        case 'set_exclusion_criterion':
        case 'add_exclusion_criterion':
            return v.criterion?.criterion ?? '';
        case 'add_concept':
        case 'replace_concept':
            return v.concept?.concept ?? '';
        case 'set_language_scope':
            return languageText(v.language_scope);
        default:
            return v.term ?? v.title ?? '';
    }
}

function editPrefill(p: AssessedProposal): string {
    if (p.operation === 'set_language_scope') {
        const scope = p.value.language_scope;
        return scope?.mode === 'restricted' ? lines(scope.languages) : (scope?.mode ?? '');
    }
    return suggestedValue(p);
}

function buildEditedValue(p: AssessedProposal, text: string): ProposalValue {
    const original = p.value;
    switch (p.operation) {
        case 'add_concept_term':
            return { term: text.trim() };
        case 'set_title':
            return { title: text.trim() };
        case 'set_question':
        case 'add_question':
            return {
                question: {
                    row_id: original.question?.row_id ?? p.target.row_id ?? '',
                    text,
                    target_facet: original.question?.target_facet,
                    required_evidence_type: original.question?.required_evidence_type,
                    synthesis_type: original.question?.synthesis_type ?? null,
                },
            };
        case 'set_inclusion_criterion':
        case 'add_inclusion_criterion':
        case 'set_exclusion_criterion':
        case 'add_exclusion_criterion':
            return { criterion: { ...original.criterion, criterion: text } };
        case 'add_concept':
        case 'replace_concept':
            return { concept: { ...original.concept, concept: text } };
        case 'set_language_scope': {
            const scope = original.language_scope;
            if (scope?.mode === 'unrestricted') return { language_scope: { mode: 'unrestricted' } };
            return {
                language_scope: {
                    mode: scope?.mode ?? 'restricted',
                    languages: text
                        .split('\n')
                        .map((x) => x.trim())
                        .filter(Boolean),
                },
            };
        }
        default:
            return original;
    }
}

function errorText(e: unknown): string {
    const err = e as Error & { detail?: { code?: string; message?: string } };
    return [err.detail?.code, err.detail?.message || err.message].filter(Boolean).join(' · ');
}

function errorCode(e: unknown): string | undefined {
    return (e as Error & { detail?: { code?: string } }).detail?.code;
}

// MetaTip keeps diagnostic run and proposal metadata available without
// letting it dominate the panel.
function MetaTip({ label, text }: { label: string; text: string }) {
    return (
        <TooltipProvider>
            <Tooltip>
                <TooltipTrigger
                    type="button"
                    aria-label={label}
                    className="inline-flex text-muted-foreground transition-colors hover:text-foreground"
                >
                    <Info className="size-4" aria-hidden="true" />
                </TooltipTrigger>
                <TooltipContent>{text}</TooltipContent>
            </Tooltip>
        </TooltipProvider>
    );
}

export default function AssistancePanel({
    workspace,
    draft,
    brief,
    onBrief,
    dirty,
    disabled,
    onFreshDraft,
    onRunChange,
}: {
    workspace: string;
    draft: Draft;
    brief: string;
    onBrief: (value: string) => void;
    dirty: boolean;
    disabled: boolean;
    onFreshDraft: (fresh: Draft) => void;
    onRunChange?: (run: AssistanceRun | null) => void;
}) {
    const [run, setRun] = useState<AssistanceRun | null>(null);
    const [receipt, setReceipt] = useState<AssistanceReceipt | null>(null);
    const [error, setError] = useState('');
    const [busyAction, setBusyAction] = useState('');
    const [choices, setChoices] = useState<Record<string, Choice>>({});
    const [edits, setEdits] = useState<Record<string, string>>({});
    const [storedApply, setStoredApply] = useState<{ key: string; body: string } | null>(null);
    const [pollExhausted, setPollExhausted] = useState(false);
    const [promptText, setPromptText] = useState('');
    const [promptStatus, setPromptStatus] = useState('');
    const [promptVersion, setPromptVersion] = useState('');
    const [aiStatus, setAIStatus] = useState<AIStatus | null>(null);
    const [providerLabel, setProviderLabel] = useState('');
    const [pastedOutput, setPastedOutput] = useState('');
    const promptRef = useRef<HTMLTextAreaElement | null>(null);
    const pollCount = useRef(0);

    const runBase = `${base}/${encodeURIComponent(workspace)}/drafts/${encodeURIComponent(draft.id)}/assistance-runs`;
    const draftPath = `${base}/${encodeURIComponent(workspace)}/drafts/${encodeURIComponent(draft.id)}`;
    const proposals = run?.output?.proposals ?? [];
    const issues = run?.output?.issues ?? [];
    const decisionsById = new Map((run?.decisions ?? []).map((d) => [d.proposal_id, d]));
    const stale = !!run && run.base_revision !== draft.revision;

    // Purely observational: lets the drawer trigger show the current run state.
    useEffect(() => {
        onRunChange?.(run);
    }, [run, onRunChange]);

    function seedEdits(next: AssessedProposal[]) {
        setEdits((prev) => {
            const seeded = { ...prev };
            for (const p of next) if (seeded[p.id] === undefined) seeded[p.id] = editPrefill(p);
            return seeded;
        });
    }

    async function loadLatestRun(): Promise<AssistanceRun | null> {
        const list = await request<{ items: AssistanceRun[] }>(runBase);
        const last = list.items[list.items.length - 1];
        if (!last) {
            setRun(null);
            return null;
        }
        const full = await request<AssistanceRun>(`${runBase}/${encodeURIComponent(last.id)}`);
        setRun(full);
        seedEdits(full.output?.proposals ?? []);
        return full;
    }

    async function refreshRunAndDraft(): Promise<void> {
        try {
            const freshRun = await loadLatestRun();
            if (freshRun) seedEdits(freshRun.output?.proposals ?? []);
        } catch {
            /* bounded below by caller-visible state */
        }
        try {
            onFreshDraft(await request<Draft>(draftPath));
        } catch {
            /* keep current editor */
        }
    }

    // Load the latest run for this draft so reloads show recorded decisions.
    useEffect(() => {
        let cancelled = false;
        void (async () => {
            try {
                const list = await request<{ items: AssistanceRun[] }>(runBase);
                if (cancelled) return;
                const last = list.items[list.items.length - 1];
                if (!last) return;
                const full = await request<AssistanceRun>(`${runBase}/${encodeURIComponent(last.id)}`);
                if (cancelled) return;
                setRun(full);
                seedEdits(full.output?.proposals ?? []);
                try {
                    const saved = localStorage.getItem(applyStoragePrefix + full.id);
                    if (saved) setStoredApply(JSON.parse(saved) as { key: string; body: string });
                } catch {
                    /* storage optional */
                }
            } catch (e) {
                if (!cancelled) setError(errorText(e));
            }
        })();
        return () => {
            cancelled = true;
        };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [draft.id, workspace]);

    // Bounded polling while a run is queued/running; cleaned up on unmount.
    useEffect(() => {
        if (!run || TERMINAL.includes(run.status)) return;
        pollCount.current = 0;
        setPollExhausted(false);
        const timer = window.setInterval(() => {
            pollCount.current += 1;
            if (pollCount.current > 40) {
                window.clearInterval(timer);
                setPollExhausted(true);
                return;
            }
            void request<AssistanceRun>(`${runBase}/${encodeURIComponent(run.id)}`)
                .then((fresh) => {
                    setRun(fresh);
                    seedEdits(fresh.output?.proposals ?? []);
                    if (TERMINAL.includes(fresh.status)) window.clearInterval(timer);
                })
                .catch(() => {
                    /* keep polling within the bound */
                });
        }, 800);
        return () => window.clearInterval(timer);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [run?.id, run?.status === 'queued' || run?.status === 'running']);

    // AI connection status only gates the Draft with AI button: the manual
    // copy-prompt/import path works without any connection, and a failed
    // fetch leaves the run button alone (a run reports its own provider error).
    useEffect(() => {
        let cancelled = false;
        getSettings()
            .then((settings) => {
                if (!cancelled) setAIStatus(settings.ai);
            })
            .catch(() => {
                /* status is advisory */
            });
        return () => {
            cancelled = true;
        };
    }, []);

    function readStoredApply(runId: string): { key: string; body: string } | null {
        try {
            const saved = localStorage.getItem(applyStoragePrefix + runId);
            return saved ? (JSON.parse(saved) as { key: string; body: string }) : null;
        } catch {
            return null;
        }
    }

    function saveStoredApply(runId: string, value: { key: string; body: string } | null) {
        setStoredApply(value);
        try {
            if (value) localStorage.setItem(applyStoragePrefix + runId, JSON.stringify(value));
            else localStorage.removeItem(applyStoragePrefix + runId);
        } catch {
            /* storage optional; in-tab state still holds the exact request */
        }
    }

    function clearCreatePending() {
        try {
            sessionStorage.removeItem(createStoragePrefix + draft.id);
        } catch {
            /* optional */
        }
    }

    async function createRun() {
        if (!run) setReceipt(null);
        setBusyAction('create');
        setError('');
        let pending: { key: string; body: string } | null = null;
        try {
            const saved = sessionStorage.getItem(createStoragePrefix + draft.id);
            if (saved) pending = JSON.parse(saved) as { key: string; body: string };
        } catch {
            /* optional */
        }
        if (!pending) {
            pending = { key: crypto.randomUUID(), body: JSON.stringify({ brief }) };
            try {
                sessionStorage.setItem(createStoragePrefix + draft.id, JSON.stringify(pending));
            } catch {
                /* retry remains available in this tab via state below */
            }
        }
        try {
            const created = await request<AssistanceRun>(runBase, 'POST', pending.body, pending.key);
            clearCreatePending();
            setRun(created);
            setChoices({});
            setEdits({});
            setReceipt(null);
            setStoredApply(null);
        } catch (e) {
            const code = errorCode(e);
            if (code === 'ASSISTANCE_RUN_CONFLICT') {
                clearCreatePending();
                setError(
                    'An assistance run is already active for this draft. Showing the existing run — one active run per draft.',
                );
                await loadLatestRun().catch(() => undefined);
            } else if (code) {
                clearCreatePending();
                setError(errorText(e));
            } else {
                setError(
                    'The run request did not complete, and its exact request and key are retained for retry. ' +
                        errorText(e),
                );
            }
        } finally {
            setBusyAction('');
        }
    }

    async function copyPrompt() {
        setBusyAction('prompt');
        setError('');
        try {
            const rendered = await renderAssistancePrompt(workspace, draft.id, {
                brief,
                evidence_ids: [IMPORT_EVIDENCE_ID],
            });
            setPromptText(rendered.prompt);
            setPromptVersion(rendered.version);
            setPromptStatus('');
            try {
                await navigator.clipboard.writeText(rendered.prompt);
                setPromptStatus('Copied. Paste it into ChatGPT, OpenCode, or another model yourself.');
            } catch {
                const el = promptRef.current;
                if (el) {
                    el.focus();
                    el.select();
                    try {
                        document.execCommand('copy');
                    } catch {
                        /* manual copy from the visible textarea below */
                    }
                }
                setPromptStatus(
                    'Clipboard copy was blocked — the exact prompt is shown below; select it and copy manually.',
                );
            }
        } catch (e) {
            setError(errorText(e));
        } finally {
            setBusyAction('');
        }
    }

    function clearImportPending() {
        try {
            sessionStorage.removeItem(importStoragePrefix + draft.id);
        } catch {
            /* optional */
        }
    }

    async function importSuggestions() {
        setBusyAction('import');
        setError('');
        let pending: { key: string; body: string } | null = null;
        try {
            const saved = sessionStorage.getItem(importStoragePrefix + draft.id);
            if (saved) pending = JSON.parse(saved) as { key: string; body: string };
        } catch {
            /* optional */
        }
        if (!pending) {
            const label = providerLabel.trim();
            pending = {
                key: crypto.randomUUID(),
                body: JSON.stringify(
                    label ? { provider_label: label, output: pastedOutput } : { output: pastedOutput },
                ),
            };
            try {
                sessionStorage.setItem(importStoragePrefix + draft.id, JSON.stringify(pending));
            } catch {
                /* retry remains available in this tab via the retained textarea */
            }
        }
        try {
            const created = await request<AssistanceRun>(`${runBase}/import`, 'POST', pending.body, pending.key);
            clearImportPending();
            setRun(created);
            setChoices({});
            setEdits({});
            seedEdits(created.output?.proposals ?? []);
            setReceipt(null);
            setStoredApply(null);
        } catch (e) {
            const code = errorCode(e);
            if (code === 'ASSISTANCE_RUN_CONFLICT') {
                clearImportPending();
                setError(
                    'An assistance run is already active for this draft. Showing the existing run — one active run per draft.',
                );
                await loadLatestRun().catch(() => undefined);
            } else if (code) {
                // Definite server response (e.g. malformed paste): the
                // server stored no run, so a corrected paste gets a new key.
                clearImportPending();
                setError(errorText(e));
            } else {
                setError(
                    'The import request did not complete, and its exact payload and key are retained for retry. ' +
                        errorText(e),
                );
            }
        } finally {
            setBusyAction('');
        }
    }

    async function cancelRun() {
        if (!run) return;
        setBusyAction('cancel');
        setError('');
        try {
            await request<AssistanceRun>(`${runBase}/${encodeURIComponent(run.id)}/cancellations`, 'POST', '{}');
            const fresh = await request<AssistanceRun>(`${runBase}/${encodeURIComponent(run.id)}`);
            setRun(fresh);
        } catch (e) {
            setError(errorText(e));
        } finally {
            setBusyAction('');
        }
    }

    const actionable = proposals.filter(
        (p) =>
            p.status !== 'blocked' &&
            !decisionsById.has(p.id) &&
            !!run &&
            run.status === 'succeeded' &&
            run.base_revision === draft.revision,
    );
    const allChosen =
        actionable.length > 0 &&
        actionable.every((p) => choices[p.id] && (choices[p.id] !== 'edit' || (edits[p.id] ?? '').trim() !== ''));

    async function applyDecisions() {
        if (!run) return;
        setBusyAction('apply');
        setError('');
        let stored = storedApply ?? readStoredApply(run.id);
        if (!stored) {
            const decisions = actionable.map((p) => {
                const choice = choices[p.id];
                if (choice === 'dismiss') return { proposal_id: p.id, action: 'dismiss' };
                if (choice === 'edit')
                    return {
                        proposal_id: p.id,
                        action: 'accept_with_edit',
                        edited_value: buildEditedValue(p, edits[p.id] ?? ''),
                    };
                return { proposal_id: p.id, action: 'accept' };
            });
            const body = JSON.stringify({
                contract_version: 1,
                draft_id: draft.id,
                run_id: run.id,
                base_revision: run.base_revision,
                decisions,
            });
            stored = { key: crypto.randomUUID(), body };
            saveStoredApply(run.id, stored);
        }
        try {
            const result = await request<AssistanceReceipt>(
                `${runBase}/${encodeURIComponent(run.id)}/decisions`,
                'POST',
                stored.body,
                stored.key,
            );
            setReceipt(result);
            await refreshRunAndDraft();
        } catch (e) {
            const code = errorCode(e);
            if (code === 'STALE_DRAFT') {
                saveStoredApply(run.id, null);
                setError(
                    'This draft was saved elsewhere since the run started, so these proposals are stale and were not applied. Your editor is still available — re-read the draft and start a new run if needed.',
                );
                await refreshRunAndDraft();
            } else if (code === 'RUN_ALREADY_DECIDED') {
                saveStoredApply(run.id, null);
                setError('This run was already decided. Showing the recorded decisions below.');
                await refreshRunAndDraft();
            } else if (code) {
                saveStoredApply(run.id, null);
                setError(errorText(e));
                await refreshRunAndDraft();
            } else {
                setError(
                    'The apply request did not complete. Its exact payload and key are retained, so retrying sends the identical request. ' +
                        errorText(e),
                );
            }
        } finally {
            setBusyAction('');
        }
    }

    const active = !!run && (run.status === 'queued' || run.status === 'running');
    const appliedFromOverlay = (run?.decisions ?? []).reduce((max, d) => Math.max(max, d.applied_revision ?? 0), 0);
    const bannerRevision = receipt ? receipt.applied_revision : appliedFromOverlay;
    const banner =
        bannerRevision > 0
            ? `Applied in revision ${bannerRevision}`
            : receipt || (run?.decisions?.length ?? 0) > 0
              ? 'Decisions recorded — nothing was applied, so no new revision was created.'
              : '';

    return (
        <Card role="region" aria-labelledby="assistance-heading" className="gap-4">
            <CardHeader>
                <CardTitle
                    id="assistance-heading"
                    role="heading"
                    aria-level={2}
                    className="text-base font-semibold tracking-tight"
                >
                    Draft with AI
                </CardTitle>
                <CardDescription>
                    A simulated (fake) provider suggests changes against saved revision {draft.revision}. Nothing
                    changes in your draft until you review each proposal and choose Apply reviewed changes.
                </CardDescription>
            </CardHeader>
            <CardContent className="grid min-w-0 gap-4">
                {error && (
                    <Alert variant="destructive">
                        <AlertDescription className="min-w-0 break-words">{error}</AlertDescription>
                    </Alert>
                )}
                {banner && (
                    <Alert role="status">
                        <AlertDescription className="min-w-0 break-words">
                            <strong>{banner}</strong>
                            {receipt && draft.revision > receipt.current_revision && (
                                <span>
                                    {' '}
                                    The draft has since moved to revision {draft.revision}; the editor shows the latest
                                    saved content.
                                </span>
                            )}
                        </AlertDescription>
                    </Alert>
                )}

                <Field>
                    <FieldLabel htmlFor="assistance-brief">Research brief</FieldLabel>
                    <Textarea
                        id="assistance-brief"
                        className="field-sizing-fixed"
                        rows={3}
                        value={brief}
                        onChange={(e) => onBrief(e.target.value)}
                    />
                </Field>
                {aiStatus && !aiStatus.available && (
                    <Alert role="status">
                        <AlertDescription className="min-w-0 break-words">
                            AI is not connected{aiStatus.reason ? `: ${aiStatus.reason}` : '.'} Set up a model
                            connection in Settings to use Draft with AI. Copy prompt and Import suggestions still
                            work without one.
                        </AlertDescription>
                    </Alert>
                )}
                <div className="flex flex-wrap items-center gap-2">
                    <Button
                        disabled={disabled || dirty || active || busyAction !== '' || aiStatus?.available === false}
                        onClick={() => void createRun()}
                    >
                        {busyAction === 'create' ? 'Starting run…' : 'Draft with AI'}
                    </Button>
                    {active && (
                        <Button variant="outline" disabled={busyAction !== ''} onClick={() => void cancelRun()}>
                            {busyAction === 'cancel' ? 'Cancelling…' : 'Cancel run'}
                        </Button>
                    )}
                    {run && (
                        <Button
                            variant="outline"
                            disabled={busyAction !== ''}
                            onClick={() => void loadLatestRun().catch((e: unknown) => setError(errorText(e)))}
                        >
                            Refresh run
                        </Button>
                    )}
                    {dirty && !active && (
                        <span className="text-sm text-muted-foreground">
                            Save your editor changes first — runs use the saved revision.
                        </span>
                    )}
                    {pollExhausted && active && (
                        <span className="text-sm text-muted-foreground">
                            Still waiting for the provider. Refresh run to check again.
                        </span>
                    )}
                    {aiStatus?.available && (
                        <span className="text-sm text-muted-foreground">
                            {aiStatus.provider} · {aiStatus.model}
                        </span>
                    )}
                </div>

                <section className="grid min-w-0 gap-3" aria-labelledby="copy-import-heading">
                    <h3 id="copy-import-heading" className="text-sm font-semibold">
                        Use your own model — copy prompt, import suggestions
                    </h3>
                    <p className="text-sm text-muted-foreground">
                        Nothing is sent by Nexus — you paste this into ChatGPT/OpenCode yourself. Nexus only receives what
                        you paste under Import suggestions, and validates it exactly like a simulated run before anything
                        can be applied.
                    </p>
                    <div className="flex flex-wrap items-center gap-2">
                        <Button variant="outline" disabled={disabled || busyAction !== ''} onClick={() => void copyPrompt()}>
                            {busyAction === 'prompt' ? 'Building prompt…' : 'Copy prompt'}
                        </Button>
                        {promptStatus && (
                            <span role="status" className="text-sm text-muted-foreground">
                                {promptStatus}
                                {promptVersion ? ` · ${promptVersion}` : ''}
                            </span>
                        )}
                    </div>
                    {promptText && (
                        <Field>
                            <FieldLabel htmlFor="assistance-prompt">
                                Prompt to copy (exactly what leaves this device, if you copy it)
                            </FieldLabel>
                            <Textarea
                                id="assistance-prompt"
                                className="field-sizing-fixed"
                                ref={promptRef}
                                rows={10}
                                readOnly
                                value={promptText}
                                onFocus={(e) => e.target.select()}
                            />
                        </Field>
                    )}
                    <Field>
                        <FieldLabel htmlFor="assistance-provider">Model used (optional, self-reported)</FieldLabel>
                        <Input
                            id="assistance-provider"
                            value={providerLabel}
                            disabled={disabled}
                            onChange={(e) => setProviderLabel(e.target.value)}
                            placeholder="ChatGPT / OpenCode / other"
                        />
                    </Field>
                    <Field>
                        <FieldLabel htmlFor="assistance-pasted-output">Paste model response</FieldLabel>
                        <Textarea
                            id="assistance-pasted-output"
                            className="field-sizing-fixed"
                            rows={8}
                            value={pastedOutput}
                            disabled={disabled}
                            onChange={(e) => setPastedOutput(e.target.value)}
                            placeholder="Paste the JSON response from your model here (plain JSON, or JSON in a code fence)."
                        />
                    </Field>
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            disabled={disabled || dirty || active || busyAction !== '' || pastedOutput.trim() === ''}
                            onClick={() => void importSuggestions()}
                        >
                            {busyAction === 'import' ? 'Importing…' : 'Import suggestions'}
                        </Button>
                        {(dirty || active) && (
                            <span className="text-sm text-muted-foreground">
                                {active
                                    ? 'One active run per draft — wait for it to finish or cancel it first.'
                                    : 'Save your editor changes first — imports are assessed against the saved revision.'}
                            </span>
                        )}
                    </div>
                </section>

                {run && (
                    <div className="grid min-w-0 gap-2 text-sm text-muted-foreground">
                        <p className="flex flex-wrap items-center gap-2">
                            <span>
                                Run {run.status} · based on revision {run.base_revision}
                            </span>
                            <MetaTip
                                label="Run details"
                                text={`${run.id} · ${
                                    run.provider === 'pasted-response'
                                        ? `Pasted response (${run.model})`
                                        : `${run.provider} · ${run.model}`
                                } · prompt ${run.prompt_version}`}
                            />
                        </p>
                        {run.status === 'failed' && (
                            <Alert variant="destructive">
                                <AlertDescription className="break-words">
                                    This run failed ({run.failure || 'provider error'}). Your draft is unchanged and fully
                                    editable.
                                </AlertDescription>
                            </Alert>
                        )}
                        {run.status === 'cancelled' && <p>This run was cancelled; its proposals cannot be applied.</p>}
                        {stale && !decisionsById.size && (
                            <Alert role="status">
                                <AlertDescription className="text-amber-700">
                                    Stale — the draft is now revision {draft.revision}, but this run was based on revision{' '}
                                    {run.base_revision}. Manual editing still works; start a new run against the latest
                                    revision.
                                </AlertDescription>
                            </Alert>
                        )}
                    </div>
                )}

                {!!run?.output?.clarifications?.length && (
                    <Alert role="status" aria-label="Clarification questions">
                        <AlertTitle role="heading" aria-level={3}>
                            Clarification questions
                        </AlertTitle>
                        <AlertDescription>
                            Informational only — answer these by deciding proposals or editing the draft, not here.
                            <ul className="mt-2 grid gap-1">
                                {run.output.clarifications.map((q, i) => (
                                    <li key={i} className="min-w-0 break-words">
                                        {q}
                                    </li>
                                ))}
                            </ul>
                        </AlertDescription>
                    </Alert>
                )}
                {!!run?.output?.warnings?.length && (
                    <ul className="grid gap-2" aria-label="Run warnings">
                        {run.output.warnings.map((w, i) => (
                            <li key={i} className="min-w-0">
                                <Alert>
                                    <AlertDescription className="break-words">{w}</AlertDescription>
                                </Alert>
                            </li>
                        ))}
                    </ul>
                )}

                {issues.length > 0 && (
                    <Alert role="status" aria-label="Model output issues">
                        <AlertTitle role="heading" aria-level={3}>
                            Not applied — model output issues ({issues.length})
                        </AlertTitle>
                        <AlertDescription>
                            Server validation dropped these suggestions; they were not applied to your draft.
                            <ul className="mt-2 grid gap-1">
                                {issues.slice(0, 20).map((issue, i) => (
                                    <li key={i} className="min-w-0 break-words">
                                        <strong>{issue.code}</strong> — {issue.message}
                                    </li>
                                ))}
                                {issues.length > 20 && <li className="min-w-0">+ {issues.length - 20} more not applied</li>}
                            </ul>
                        </AlertDescription>
                    </Alert>
                )}

                {run?.status === 'succeeded' && proposals.length === 0 && (
                    <p className="text-sm text-muted-foreground">This run finished without proposals.</p>
                )}

                {proposals.length > 0 && (
                    <div className="grid min-w-0 gap-3">
                        <h3 className="text-sm font-semibold">
                            Proposals ({proposals.length})
                            {issues.length > 0 && (
                                <span className="font-normal text-muted-foreground"> · {issues.length} not applied</span>
                            )}
                        </h3>
                        {proposals.map((p) => {
                            const decided = decisionsById.get(p.id);
                            const blocked = p.status === 'blocked';
                            const isStale = stale && !decided;
                            const isActionable = !decided && !blocked && !isStale && run?.status === 'succeeded';
                            return (
                                <Card key={p.id} size="sm" className="gap-3">
                                    <CardContent className="grid min-w-0 gap-3">
                                            <div className="flex min-w-0 flex-wrap items-center gap-2">
                                                <h3 className="text-sm font-semibold">
                                                    {operationLabels[p.operation] ?? p.operation} —{' '}
                                                    {fieldLabels[p.target.field] ?? p.target.field}
                                                </h3>
                                                <Badge variant={p.material ? 'secondary' : 'outline'}>
                                                    {p.material ? 'Material' : 'Not material'}
                                                </Badge>
                                                <span className="ml-auto">
                                                    <MetaTip
                                                        label="Proposal details"
                                                        text={`${run?.provider} · ${run?.model} · prompt ${run?.prompt_version} · base revision ${run?.base_revision} · proposal ${p.id}`}
                                                    />
                                                </span>
                                                {decided ? (
                                                    <Badge variant={decided.action === 'dismiss' ? 'secondary' : 'default'}>
                                                        {decided.action === 'dismiss'
                                                            ? 'Dismissed'
                                                            : decided.applied_revision
                                                              ? `Applied in revision ${decided.applied_revision}`
                                                              : 'Accepted'}
                                                    </Badge>
                                                ) : blocked ? (
                                                    <Badge variant="destructive">
                                                        Blocked{p.block_reason ? ` — ${p.block_reason}` : ''}
                                                    </Badge>
                                                ) : isStale ? (
                                                    <Badge variant="outline" className="text-amber-700">
                                                        Stale — based on revision {run?.base_revision}
                                                    </Badge>
                                                ) : run?.status === 'cancelled' ? (
                                                    <Badge variant="outline">Not actionable — run cancelled</Badge>
                                                ) : (
                                                    <Badge variant="secondary">Awaiting your decision</Badge>
                                                )}
                                            </div>

                                        <dl className="grid min-w-0 gap-2 text-sm sm:grid-cols-2">
                                            <div className="min-w-0">
                                                <dt className="font-medium">Current (saved revision {draft.revision})</dt>
                                                <dd className="mt-1 rounded-lg bg-muted/50 p-3 break-words whitespace-pre-wrap">
                                                    {currentValue(p, draft.snapshot)}
                                                </dd>
                                            </div>
                                            <div className="min-w-0">
                                                <dt className="font-medium">Suggested</dt>
                                                <dd className="mt-1 rounded-lg bg-muted/50 p-3 break-words whitespace-pre-wrap">
                                                    {suggestedValue(p)}
                                                    {p.operation === 'add_concept' && p.value.concept?.synonyms?.length ? (
                                                        <span className="block text-muted-foreground">
                                                            Synonyms: {p.value.concept.synonyms.join(', ')}
                                                        </span>
                                                    ) : null}
                                                    {(p.operation === 'set_question' || p.operation === 'add_question') &&
                                                    p.value.question ? (
                                                        <span className="block text-muted-foreground">
                                                            Facet: {p.value.question.target_facet} · Evidence:{' '}
                                                            {p.value.question.required_evidence_type}
                                                        </span>
                                                    ) : null}
                                                </dd>
                                            </div>
                                        </dl>

                                        <p className="min-w-0 text-sm break-words">{p.rationale}</p>
                                        {!!p.assumptions?.length && (
                                            <ul className="grid gap-0.5 text-sm text-muted-foreground">
                                                {p.assumptions.map((a, i) => (
                                                    <li key={i} className="break-words">
                                                        Assumption: {a}
                                                    </li>
                                                ))}
                                            </ul>
                                        )}

                                        {isActionable && (
                                            <FieldSet className="min-w-0">
                                                <FieldLegend variant="label">Your decision for this proposal</FieldLegend>
                                                {(
                                                    [
                                                        ['accept', 'Accept'],
                                                        ['edit', 'Edit suggested value'],
                                                        ['dismiss', 'Dismiss'],
                                                    ] as [Choice, string][]
                                                ).map(([value, label]) => (
                                                    <Field key={value} orientation="horizontal">
                                                        <input
                                                            id={`decision-${p.id}-${value}`}
                                                            type="radio"
                                                            name={`decision-${p.id}`}
                                                            className="mt-0.5 size-4 shrink-0 accent-primary focus:outline-2"
                                                            checked={choices[p.id] === value}
                                                            disabled={disabled || busyAction === 'apply'}
                                                            onChange={() => setChoices((prev) => ({ ...prev, [p.id]: value }))}
                                                        />
                                                        <FieldLabel
                                                            htmlFor={`decision-${p.id}-${value}`}
                                                            className="font-normal"
                                                        >
                                                            {label}
                                                        </FieldLabel>
                                                    </Field>
                                                ))}
                                                {choices[p.id] === 'edit' && (
                                                    <Field>
                                                        <FieldLabel htmlFor={`edited-value-${p.id}`}>Edited value</FieldLabel>
                                                        <Textarea
                                                            id={`edited-value-${p.id}`}
                                                            className="field-sizing-fixed"
                                                            aria-label={`Edited value for ${operationLabels[p.operation] ?? p.operation}`}
                                                            rows={3}
                                                            value={edits[p.id] ?? editPrefill(p)}
                                                            disabled={disabled || busyAction === 'apply'}
                                                            onChange={(e) =>
                                                                setEdits((prev) => ({ ...prev, [p.id]: e.target.value }))
                                                            }
                                                        />
                                                    </Field>
                                                )}
                                            </FieldSet>
                                        )}
                                    </CardContent>
                                </Card>
                            );
                        })}

                        <div className="flex flex-wrap items-center gap-2">
                            {actionable.length > 0 && (
                                <Button
                                    disabled={
                                        disabled ||
                                        busyAction !== '' ||
                                        (!storedApply && (!allChosen || dirty || !run || run.status !== 'succeeded'))
                                    }
                                    onClick={() => void applyDecisions()}
                                >
                                    {busyAction === 'apply'
                                        ? 'Applying…'
                                        : storedApply && !receipt
                                          ? 'Retry apply (exact request)'
                                          : 'Apply reviewed changes'}
                                </Button>
                            )}
                            {storedApply && (receipt || (run?.decisions?.length ?? 0) > 0) && (
                                <Button
                                    variant="outline"
                                    disabled={disabled || busyAction !== ''}
                                    onClick={() => void applyDecisions()}
                                >
                                    Retry apply request (safe replay)
                                </Button>
                            )}
                            {dirty && actionable.length > 0 && (
                                <span className="text-sm text-muted-foreground">
                                    Save or discard editor changes before applying — this run is based on saved revision{' '}
                                    {run?.base_revision}.
                                </span>
                            )}
                            {!allChosen && actionable.length > 0 && !storedApply && (
                                <span className="text-sm text-muted-foreground">
                                    Choose Accept, Edit, or Dismiss for every proposal above.
                                </span>
                            )}
                        </div>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
