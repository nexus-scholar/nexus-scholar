import { Head } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import ResearchAudit from '../components/ResearchAudit';

type Question = { row_id: string; text: string; target_facet?: string; required_evidence_type?: string; synthesis_type?: string | null };
type Criterion = { criterion?: string; maps_to_rqs?: string[] | null; reason_category?: string | null };
type Concept = { concept?: string; synonyms?: string[] | null; boolean_operator?: string | null };
type Intent = Record<string, unknown> & { research_questions?: Question[]; inclusion_criteria?: (Criterion | null)[] | null; exclusion_criteria?: (Criterion | null)[] | null; core_concepts?: (Concept | null)[] | null; language_scope?: { mode: string; languages?: string[] } };
type Snapshot = { intent: Intent; field_origins: Record<string, string> };
type Draft = { id: string; revision: number; state: string; snapshot: Snapshot; template_id: string; template_version: string; review_id?: string };
type Workspace = { id: string; name: string };
type EffectiveField = { path: string; value: { mode?: string; languages?: string[] }; origin?: string; label?: string };
type Preview = { preview_id: string; fingerprint: string; draft_revision: number; required_acknowledgments: string[]; effective: EffectiveField[]; search_plan: { concepts?: Concept[]; query_summary?: string }; question_references: unknown; warnings: string[]; expires_at: string; canonical_bytes: string; encoding_profile?: string; template_id?: string; template_version?: string; compiler_version?: string; status: string };
type Receipt = { review_id: string; protocol_version: number; fingerprint: string; [key: string]: unknown };
type Readback = { receipt: Receipt; canonical_bytes: string; fingerprint: string; encoding_profile: string; status: string };
type RestoreInspection = { restore_id: string; workspace_id: string; workspace_name: string; snapshot_at: string; schema_version: number; created_by_actor: string; previous_owner: string; manifest_digest: string; package_digest: string; snapshot_digest: string; audit_tail_sequence: number; audit_tail_hash: string; recovery: boolean; receiving_actor: string; requires: string; access_granted_label: string };
type RestoreStatus = RestoreInspection & { state: string; workspace: Workspace; recovery_event_id: string; granted_to: string };
type Pending = { path: string; method: string; body: string; key: string; kind: 'workspace' | 'create' | 'save' | 'confirm'; workspace?: string };
type Problem = { code?: string; field?: string; message?: string; current_revision?: number };
type View = 'draft' | 'protocol' | 'audit';

const base = '/api/v1/research/workspaces';
const input = 'w-full min-w-0 rounded-lg bg-zinc-50 px-3.5 py-2.5 text-[15px] leading-6 text-zinc-950 ring-1 ring-inset ring-zinc-950/15 placeholder:text-zinc-500 focus:bg-white focus:ring-2 focus:ring-indigo-600 disabled:opacity-60';
const button = 'inline-flex min-h-10 items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-sm font-medium text-zinc-700 hover:bg-zinc-100 hover:text-zinc-950 disabled:opacity-50';
const primary = 'inline-flex min-h-10 items-center justify-center gap-2 rounded-lg bg-indigo-700 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-800 disabled:opacity-50';
const panel = 'min-w-0 rounded-xl bg-white p-4 sm:p-7';
const chip = 'inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium ring-1 ring-inset';
const blank = (): Snapshot => ({ intent: {}, field_origins: {} });
const id = () => crypto.randomUUID();
const retryStorage = 'nexus-research-confirmation-retry';
const ackLabels: Record<string, string> = {
    IMMUTABLE_PROTOCOL_V1: 'I understand that confirming locks this protocol as version 1',
};

function xsrfToken(): string {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    if (!cookie) throw new Error('CSRF token missing. Relaunch Nexus.');
    return decodeURIComponent(cookie.slice('XSRF-TOKEN='.length));
}

async function problem(response: Response): Promise<Error & { detail?: Problem }> {
    const data = await response.json().catch(() => ({}));
    const error = new Error(data.detail?.message || `Request failed (${response.status}).`) as Error & { detail?: Problem };
    error.detail = data.detail;
    return error;
}

async function request<T>(path: string, method = 'GET', body?: string, key?: string): Promise<T> {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (body !== undefined) {
        headers['Content-Type'] = 'application/json';
        headers['X-XSRF-TOKEN'] = xsrfToken();
    }
    if (key) headers['Idempotency-Key'] = key;
    const response = await fetch(path, { method, headers, body, credentials: 'same-origin', cache: 'no-store' });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) {
        const error = new Error(data.detail?.message || `Request failed (${response.status}).`) as Error & { detail?: Problem };
        error.detail = data.detail;
        throw error;
    }
    return data as T;
}

function Field({ label, value, onChange, multiline = false }: { label: string; value: string; onChange: (value: string) => void; multiline?: boolean }) {
    return <label className="grid min-w-0 gap-1.5 text-sm font-medium text-zinc-700">{label}{multiline
        ? <textarea className={input} rows={3} value={value} onChange={(e) => onChange(e.target.value)} />
        : <input className={input} value={value} onChange={(e) => onChange(e.target.value)} />}</label>;
}

function decodeProtocol(bytes: string | undefined): Record<string, unknown> | null {
    if (!bytes) return null;
    try {
        const binary = atob(bytes.replace(/\s/g, ''));
        const data = Uint8Array.from(binary, (c) => c.charCodeAt(0));
        const parsed = JSON.parse(new TextDecoder().decode(data)) as unknown;
        return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed as Record<string, unknown> : null;
    } catch { return null; }
}

function languageName(code: string): string {
    const names: Record<string, string> = { en: 'English', fr: 'French', ar: 'Arabic', de: 'German', es: 'Spanish', it: 'Italian', pt: 'Portuguese', nl: 'Dutch', zh: 'Chinese', ja: 'Japanese' };
    return names[code.split('-')[0].toLowerCase()] ?? code;
}

function languageText(scope: { mode?: string; languages?: string[] } | undefined, label: string | undefined): string {
    const baseLabel = label?.replace(/\s*·\s*Template default\s*$/, '');
    if (baseLabel) return baseLabel;
    if (scope?.mode === 'unrestricted') return 'No language restriction';
    if (scope?.languages?.length === 1) return `${languageName(scope.languages[0])} only`;
    if (scope?.languages?.length) return scope.languages.map(languageName).join(', ');
    return 'Not specified';
}

function provenanceText(origin: string | undefined): string | null {
    if (origin === 'researcher') return 'Chosen by you';
    if (origin === 'template') return 'Template default';
    return origin || null;
}

function fmt(value: unknown): string {
    if (value === null || value === undefined || value === '') return '—';
    if (typeof value === 'boolean') return value ? 'Yes' : 'No';
    if (Array.isArray(value)) return value.length ? value.map((v) => String(v)).join(', ') : 'None';
    if (typeof value === 'object') return JSON.stringify(value);
    return String(value);
}

type DetailRow = { key: string; label: string; value: string };
function TechnicalDetails({ rows, bytes, bytesLabel }: { rows: DetailRow[]; bytes?: string; bytesLabel: string }) {
    const [copied, setCopied] = useState('');
    async function copy(row: DetailRow) {
        try { await navigator.clipboard.writeText(row.value); }
        catch {
            const area = document.createElement('textarea');
            area.value = row.value; document.body.appendChild(area); area.select();
            document.execCommand('copy'); area.remove();
        }
        setCopied(row.key);
        window.setTimeout(() => setCopied((c) => c === row.key ? '' : c), 2000);
    }
    function downloadBytes() {
        if (!bytes) return;
        const url = URL.createObjectURL(new Blob([bytes], { type: 'text/plain;charset=utf-8' }));
        const link = document.createElement('a');
        link.href = url; link.download = 'protocol-v1-canonical-bytes.b64.txt'; link.click();
        URL.revokeObjectURL(url);
    }
    return <details className="min-w-0 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]">
        <summary className="cursor-pointer font-semibold">Technical details</summary>
        <div className="mt-4 grid min-w-0 gap-4">
            <dl className="grid min-w-0 gap-3">
                {rows.map((row) => <div key={row.key} className="grid min-w-0 gap-1 sm:grid-cols-[180px_minmax(0,1fr)_auto] sm:items-start">
                    <dt className="text-sm font-medium text-zinc-600">{row.label}</dt>
                    <dd className="min-w-0 break-all font-mono text-xs leading-relaxed">{row.value}</dd>
                    <button type="button" className={button} onClick={() => void copy(row)} aria-label={`Copy ${row.label}`}>{copied === row.key ? 'Copied' : 'Copy'}</button>
                </div>)}
            </dl>
            {bytes && <div className="grid min-w-0 gap-2">
                <div className="flex flex-wrap items-center gap-2"><span className="text-sm font-medium text-zinc-600">{bytesLabel}</span>
                    <button type="button" className={button} onClick={() => void copy({ key: 'bytes', label: bytesLabel, value: bytes })}>{copied === 'bytes' ? 'Copied' : 'Copy canonical bytes'}</button>
                    <button type="button" className={button} onClick={downloadBytes}>Download canonical bytes</button></div>
                <pre className="max-h-64 min-w-0 overflow-auto whitespace-pre-wrap break-all rounded bg-white p-3 font-mono text-[11px] leading-relaxed">{bytes}</pre>
            </div>}
        </div>
    </details>;
}

function ReadableProtocol({ doc, languageOrigin, languageLabel }: { doc: Record<string, unknown>; languageOrigin?: string; languageLabel?: string }) {
    const obj = (v: unknown) => v && typeof v === 'object' && !Array.isArray(v) ? v as Record<string, unknown> : {};
    const list = (v: unknown) => Array.isArray(v) ? v : [];
    const metadata = obj(doc.metadata);
    const epistemology = obj(doc.epistemology);
    const strategy = obj(doc.search_strategy);
    const screening = obj(doc.screening_criteria);
    const verification = obj(doc.verification);
    const questions = list(doc.research_questions) as Record<string, unknown>[];
    const concepts = list(strategy.core_concepts) as Record<string, unknown>[];
    const inclusion = list(screening.inclusion) as Record<string, unknown>[];
    const exclusion = list(screening.exclusion) as Record<string, unknown>[];
    const languageScope = strategy.language_scope as { mode?: string; languages?: string[] } | undefined;
    const provenance = provenanceText(languageOrigin);
    const language = languageText(languageScope, languageLabel);
    const material: [string, unknown][] = ([
        ['Lead researcher', metadata.lead_researcher],
        ['Unit of analysis', epistemology.unit_of_analysis],
        ['Primary paradigm', epistemology.primary_paradigm],
        ['Trustworthiness framework', epistemology.trustworthiness_framework],
        ['Databases', strategy.target_databases],
        ['Date range', (() => { const r = obj(strategy.date_range); return r.start_year || r.end_year ? `${fmt(r.start_year)} – ${fmt(r.end_year)}` : undefined; })()],
        ['Candidate pool size', (() => { const p = obj(strategy.target_candidate_pool_size); return p.min || p.max ? `${fmt(p.min)} – ${fmt(p.max)} candidates` : undefined; })()],
        ['Open access preferred', strategy.open_access_preferred],
        ['Two-tier screening', screening.two_tier_screening],
        ['Retraction check', verification.retraction_check_required],
        ['Funding / conflict check', verification.coi_and_funding_audit_required],
        ['Reproducibility check', verification.reproducibility_das_cas_check],
        ['Minimum trust score', verification.minimum_trust_score_threshold],
        ['Golden seeds', strategy.golden_seeds],
        ['Project slug', doc.project_slug],
    ] as [string, unknown][]).filter(([, v]) => v !== undefined && v !== null && v !== '' && !(Array.isArray(v) && v.length === 0));
    const criterionRow = (c: Record<string, unknown>, i: number) => <li key={String(c.id ?? i)} className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 ring-1 ring-zinc-950/[0.04] p-3">
        <span className="min-w-0 break-words font-medium">{String(c.criterion ?? '')}</span>
        <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-zinc-600">
            {Array.isArray(c.maps_to_rqs) && c.maps_to_rqs.length > 0 && <span>Maps to {(c.maps_to_rqs as unknown[]).map(String).join(', ')}</span>}
            {c.reason_category != null && String(c.reason_category) !== '' && <span>Reason: {String(c.reason_category)}</span>}
        </span>
    </li>;
    return <div className="grid min-w-0 gap-8 text-[15px] leading-relaxed">
        <section className="grid min-w-0 gap-3"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Language rule</h3>
            <p className="min-w-0 break-words"><span className="font-semibold">{language}</span>
                {provenance && <span className={`${chip} ml-2 bg-amber-400/20 text-amber-800 ring-amber-600/20`}>{provenance}</span>}</p></section>
        <section className="grid min-w-0 gap-3"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Research questions</h3>
            <ol className="grid min-w-0 gap-3">{questions.map((q, i) => <li key={String(q.id ?? i)} className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 ring-1 ring-zinc-950/[0.04] p-3">
                <span className="min-w-0 break-words"><strong>{String(q.id ?? `RQ${i + 1}`)}.</strong> {String(q.text ?? '')}</span>
                <span className="flex flex-wrap gap-x-4 text-sm text-zinc-600">
                    {q.target_facet != null && String(q.target_facet) !== '' && <span>Facet: {String(q.target_facet)}</span>}
                    {q.required_evidence_type != null && String(q.required_evidence_type) !== '' && <span>Evidence: {String(q.required_evidence_type)}</span>}
                    {q.synthesis_type != null && String(q.synthesis_type) !== '' && <span>Synthesis: {String(q.synthesis_type)}</span>}
                </span></li>)}</ol></section>
        <section className="grid min-w-0 gap-3"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Eligibility criteria</h3>
            <div className="grid min-w-0 gap-4 md:grid-cols-2">
                <div className="grid content-start gap-2"><h4 className="font-semibold text-green-900">Include</h4><ul className="grid gap-2">{inclusion.map(criterionRow)}</ul></div>
                <div className="grid content-start gap-2"><h4 className="font-semibold text-red-900">Exclude</h4><ul className="grid gap-2">{exclusion.map(criterionRow)}</ul></div>
            </div></section>
        <section className="grid min-w-0 gap-3"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Search plan</h3>
            <ul className="grid min-w-0 gap-2">{concepts.map((c, i) => <li key={i} className="grid min-w-0 gap-1 rounded-lg bg-zinc-50 ring-1 ring-zinc-950/[0.04] p-3">
                <span className="min-w-0"><strong className="break-words">{String(c.concept ?? '')}</strong>{c.boolean_operator != null && String(c.boolean_operator) !== '' && <span className="text-zinc-600"> · {String(c.boolean_operator)}</span>}</span>
                {Array.isArray(c.synonyms) && c.synonyms.length > 0 && <span className="min-w-0 break-words text-sm text-zinc-600">Synonyms: {(c.synonyms as unknown[]).map(String).join(', ')}</span>}
            </li>)}</ul></section>
        {material.length > 0 && <section className="grid min-w-0 gap-3"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Other settings</h3>
            <dl className="grid min-w-0 gap-x-6 gap-y-2 sm:grid-cols-2">{material.map(([label, value]) => <div key={label} className="grid min-w-0 gap-0.5 border-b border-zinc-950/[0.05] pb-2">
                <dt className="text-sm font-medium text-zinc-500">{label}</dt><dd className="min-w-0 break-words">{fmt(value)}</dd></div>)}</dl></section>}
    </div>;
}

export default function Research() {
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
    const [view, setView] = useState<View>('draft');
    const [reviewsOpen, setReviewsOpen] = useState(false);
    const [auditLocks, setAuditLocks] = useState<Record<string, boolean>>({});
    const [restoreStage, setRestoreStage] = useState<'idle' | 'inspecting' | 'ready' | 'restoring' | 'restored' | 'rejected'>('idle');
    const [restoreFile, setRestoreFile] = useState<File | null>(null);
    const [restoreInspection, setRestoreInspection] = useState<RestoreInspection | null>(null);
    const [restoreOutcome, setRestoreOutcome] = useState<RestoreStatus | null>(null);
    const [restoreAcknowledged, setRestoreAcknowledged] = useState(false);
    const [restoreMessage, setRestoreMessage] = useState('');
    const auditGenerations = useRef<Record<string, number>>({});
    const workspaceGeneration = useRef(0);
    const selectionGeneration = useRef(0);
    const protocolHeading = useRef<HTMLHeadingElement>(null);
    const draftHeading = useRef<HTMLHeadingElement>(null);
    const reviewsButton = useRef<HTMLButtonElement>(null);
    const drawerPanel = useRef<HTMLDivElement>(null);
    const pendingFocus = useRef<'protocol' | 'draft' | null>(null);
    const dirty = !!draft && JSON.stringify(snapshot) !== JSON.stringify(draft.snapshot);
    const path = `${base}/${encodeURIComponent(workspace)}/drafts`;
    const auditLocked = !!auditLocks[workspace];
    const reviewTitle = String((draft ? snapshot.intent.title : undefined) || draft?.snapshot.intent.title || '') || 'Untitled draft';

    useEffect(() => {
        if (pendingFocus.current === 'protocol' && view === 'protocol') { protocolHeading.current?.focus(); pendingFocus.current = null; }
        else if (pendingFocus.current === 'draft' && view === 'draft' && draft) { draftHeading.current?.focus(); pendingFocus.current = null; }
    }, [view, preview, receipt, readback, draft]);

    useEffect(() => {
        if (!reviewsOpen) return;
        drawerPanel.current?.querySelector<HTMLElement>('select, button, input')?.focus();
        const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.preventDefault(); setReviewsOpen(false); reviewsButton.current?.focus(); } };
        document.addEventListener('keydown', onKey);
        return () => document.removeEventListener('keydown', onKey);
    }, [reviewsOpen]);

    async function loadWorkspaces() {
        try { setWorkspaces((await request<{ items: Workspace[] }>(base)).items); }
        catch (e) { setError((e as Error).message); }
    }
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
        } catch { /* Storage is optional; the current tab can still retry. */ }
    }, []);
    async function loadDrafts(w: string) {
        const generation = ++workspaceGeneration.current;
        try {
            const result = await request<{ items: Draft[] }>(`${base}/${encodeURIComponent(w)}/drafts`);
            if (generation === workspaceGeneration.current) setDrafts(result.items);
        } catch (e) { if (generation === workspaceGeneration.current) setError((e as Error).message); }
    }
    function open(d: Draft) {
        const selection = ++selectionGeneration.current;
        setDraft(d); setSnapshot(d.snapshot); setCurrent(null); setPreview(null); setReceipt(null); setReadback(null); setAcks([]); setError('');
        setErrorField('');
        setView('draft');
        pendingFocus.current = 'draft';
        if (d.review_id) {
            const generation = workspaceGeneration.current;
            void request<Readback>(`${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(d.review_id)}/protocols/1`)
                .then((result) => { if (generation === workspaceGeneration.current && selection === selectionGeneration.current) { setReadback(result); setReceipt(result.receipt); } })
                .catch((e: unknown) => { if (generation === workspaceGeneration.current && selection === selectionGeneration.current) failure(e); });
        }
    }
    function clearPending() {
        setPending(null);
        try { sessionStorage.removeItem(retryStorage); } catch { /* Optional storage. */ }
    }
    function selectWorkspace(w: string) {
        if (busy) return;
        if ((dirty || pending) && !window.confirm('Discard unsaved edits or an unresolved request?')) return;
        selectionGeneration.current++;
        setWorkspace(w); setDraft(null); setSnapshot(blank()); setDrafts([]); setPreview(null); setReceipt(null); setReadback(null); setCurrent(null); clearPending(); setError('');
        setView('draft');
        if (w) void loadDrafts(w); else workspaceGeneration.current++;
    }
    function edit(field: string, value: unknown) {
        setSnapshot((s) => {
            const intent = { ...s.intent };
            const origins = { ...s.field_origins };
            if (value === undefined) { delete intent[field]; delete origins[field]; }
            else { intent[field] = value; origins[field] = 'researcher'; }
            return { intent, field_origins: origins };
        });
        setPreview(null); setAcks([]);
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
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current) setCurrent(result);
                })
                .catch((x: Error) => {
                    if (generation === workspaceGeneration.current && selection === selectionGeneration.current) setError(x.message);
                });
        }
    }
    async function run(operation: Pending) {
        if (operation.kind !== 'workspace' && auditLocks[operation.workspace || workspace]) return;
        if (operation.kind !== 'workspace') {
            const w = operation.workspace || workspace;
            auditGenerations.current[w] = (auditGenerations.current[w] ?? 0) + 1;
        }
        setPending(operation); setBusy(true); setError('');
        if (operation.kind === 'confirm') {
            try { sessionStorage.setItem(retryStorage, JSON.stringify(operation)); } catch { /* Retry remains available in this tab. */ }
        }
        try {
            const result = await request<Workspace | Draft | Receipt>(operation.path, operation.method, operation.body, operation.key);
            if (operation.kind !== 'workspace') {
                const w = operation.workspace || workspace;
                auditGenerations.current[w] = (auditGenerations.current[w] ?? 0) + 1;
            }
            clearPending();
            if (operation.kind === 'workspace') {
                const w = result as Workspace;
                await loadWorkspaces(); setName(''); setWorkspace(w.id); setDraft(null); setDrafts([]); setPreview(null); setReceipt(null); setReadback(null); setView('draft'); void loadDrafts(w.id);
            } else if (operation.kind === 'confirm') {
                const r = result as Receipt;
                setReceipt(r);
                setDraft((d) => d ? { ...d, state: 'confirmed', review_id: r.review_id } : d);
                setDrafts([]);
                pendingFocus.current = 'protocol';
                setView('protocol');
                await loadDrafts(operation.workspace || workspace);
                try { setReadback(await request<Readback>(`${base}/${encodeURIComponent(operation.workspace || workspace)}/reviews/${encodeURIComponent(r.review_id)}/protocols/${r.protocol_version}`)); }
                catch (e) { failure(e); }
            } else {
                open(result as Draft); await loadDrafts(workspace);
            }
        } catch (e) { failure(e); }
        finally { setBusy(false); }
    }
    function write(kind: Pending['kind'], target: string, method: string, data: unknown) {
        if (kind !== 'workspace' && auditLocked) return;
        void run({ kind, path: target, method, body: JSON.stringify(data), key: id(), workspace });
    }
    async function downloadBackup() {
        if (!workspace) return;
        setBusy(true); setError('');
        try {
            const response = await fetch(`${base}/${encodeURIComponent(workspace)}/backups`, {
                method: 'POST', credentials: 'same-origin', cache: 'no-store',
                headers: { Accept: 'application/zip', 'X-XSRF-TOKEN': xsrfToken() },
            });
            if (!response.ok) throw await problem(response);
            const blob = await response.blob();
            const disposition = response.headers.get('Content-Disposition') ?? '';
            const filename = /filename="?([^";]+)"?/i.exec(disposition)?.[1] ?? `nexus-workspace-${workspace}.zip`;
            const url = URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = url; link.download = filename; link.click();
            URL.revokeObjectURL(url);
        } catch (e) { failure(e); } finally { setBusy(false); }
    }
    function resetRestore() {
        setRestoreStage('idle'); setRestoreFile(null); setRestoreInspection(null); setRestoreOutcome(null);
        setRestoreAcknowledged(false); setRestoreMessage('');
    }
    function adoptRestored(status: RestoreStatus) {
        const restored = status.workspace;
        setName(''); setWorkspace(restored.id); setDraft(null); setSnapshot(blank()); setDrafts([]);
        setPreview(null); setReceipt(null); setReadback(null); setCurrent(null); clearPending(); setError('');
        setView('draft'); void loadDrafts(restored.id);
    }
    async function inspectRestore() {
        if (!restoreFile) return;
        setBusy(true); setError(''); setRestoreMessage(''); setRestoreInspection(null); setRestoreOutcome(null);
        setRestoreAcknowledged(false); setRestoreStage('inspecting');
        try {
            const form = new FormData();
            form.append('package', restoreFile);
            const response = await fetch('/api/v1/research/workspace-restores', {
                method: 'POST', credentials: 'same-origin', cache: 'no-store',
                headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() }, body: form,
            });
            if (!response.ok) throw await problem(response);
            setRestoreInspection(await response.json() as RestoreInspection);
            setRestoreStage('ready');
        } catch (e) {
            setRestoreMessage((e as Error).message);
            setRestoreStage('rejected');
        } finally { setBusy(false); }
    }
    async function confirmRestore() {
        if (!restoreInspection || !restoreAcknowledged) return;
        setBusy(true); setError(''); setRestoreMessage(''); setRestoreStage('restoring');
        try {
            const response = await fetch(`/api/v1/research/workspace-restores/${encodeURIComponent(restoreInspection.restore_id)}/confirmations`, {
                method: 'POST', credentials: 'same-origin', cache: 'no-store',
                headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
                body: JSON.stringify({ manifest_digest: restoreInspection.manifest_digest, acknowledgment: 'RESTORE_AND_TAKE_OWNERSHIP' }),
            });
            if (!response.ok) throw await problem(response);
            const status = await response.json() as RestoreStatus;
            setRestoreOutcome(status);
            setRestoreStage('restored');
            await loadWorkspaces();
            adoptRestored(status);
        } catch (e) {
            setRestoreMessage((e as Error).message);
            setRestoreStage('rejected');
        } finally { setBusy(false); }
    }
    async function makePreview() {
        if (!draft || auditLocked) return;
        setBusy(true); setError(''); setPreview(null); setAcks([]);
        try {
            const p = await request<Preview>(`${path}/${encodeURIComponent(draft.id)}/previews`, 'POST', JSON.stringify({ expected_revision: draft.revision }));
            setPreview(p); setAcks([]);
            pendingFocus.current = 'protocol';
            setView('protocol');
        } catch (e) { failure(e); } finally { setBusy(false); }
    }
    async function retryReadback(r: Receipt) {
        const selection = selectionGeneration.current;
        const generation = workspaceGeneration.current;
        try {
            const result = await request<Readback>(`${base}/${encodeURIComponent(workspace)}/reviews/${encodeURIComponent(r.review_id)}/protocols/${r.protocol_version}`);
            if (selection === selectionGeneration.current && generation === workspaceGeneration.current) setReadback(result);
        } catch (e) {
            if (selection === selectionGeneration.current && generation === workspaceGeneration.current) failure(e);
        }
    }
    function goToSection(target: string) {
        const el = document.getElementById(target);
        if (!el) return;
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
        el.focus({ preventScroll: true });
    }
    function openFromList(d: Draft) {
        if (dirty && !window.confirm('Discard unsaved edits?')) return;
        setReviewsOpen(false);
        open(d);
    }
    const intent = snapshot.intent;
    const questions = intent.research_questions ?? [];
    const updateQuestion = (index: number, changes: Partial<Question>) => edit('research_questions', questions.map((q, i) => i === index ? { ...q, ...changes } : q));
    const text = (key: string) => typeof intent[key] === 'string' ? intent[key] as string : '';
    const draftPath = draft ? `${path}/${encodeURIComponent(draft.id)}` : '';
    const fieldTarget = errorField.includes('research_questions') ? 'research-questions'
        : errorField.includes('inclusion_criteria') ? 'inclusion-criteria'
        : errorField.includes('exclusion_criteria') ? 'exclusion-criteria'
        : errorField.includes('core_concepts') || errorField.includes('search_strategy') || errorField.includes('language') || errorField.includes('year') || errorField.includes('databases') ? 'search-plan'
        : ['title', 'project_slug', 'lead_researcher', 'unit_of_analysis', 'epistemological_rationale'].some((x) => errorField.includes(x)) ? 'review-details'
        : 'review-details';

    const previewDoc = preview ? decodeProtocol(preview.canonical_bytes) : null;
    const readbackDoc = readback ? decodeProtocol(readback.canonical_bytes) : null;
    const previewStale = !!preview && !!draft && (preview.draft_revision !== draft.revision || dirty);
    const snapshotLanguageOrigin = intent.language_scope ? 'researcher' : ((draft?.snapshot.field_origins ?? {})['language_scope'] === 'researcher' && draft?.snapshot.intent.language_scope ? 'researcher' : 'template');
    const querySummary = preview?.search_plan?.query_summary;

    const workspacePanels = workspace && <div className="grid min-w-0 content-start gap-5">
        <section><div className="mb-2 flex items-center justify-between gap-2"><h2 className="text-base font-semibold tracking-tight text-zinc-950">Reviews and drafts</h2></div>
            <button className={`${button} w-full justify-start bg-white text-indigo-800 ring-1 ring-inset ring-zinc-950/10`} disabled={auditLocked || busy || !!pending || dirty} onClick={() => write('create', path, 'POST', { template_id: 'PRISMA_SLR', template_version: '1', snapshot: blank() })}>New Systematic draft</button>
            {drafts.length === 0 ? <p className="mt-3 text-sm text-zinc-600">No drafts yet. Create a Systematic draft to start writing the protocol.</p> :
            <ul className="mt-3 grid gap-1">{drafts.map((d) => <li key={d.id} className="min-w-0"><button disabled={busy || !!pending} className={`w-full min-w-0 rounded-lg px-3 py-2.5 text-left text-sm hover:bg-indigo-50/70 disabled:opacity-50 ${draft?.id === d.id ? 'bg-indigo-50 font-semibold text-indigo-950' : 'text-zinc-700'}`} aria-current={draft?.id === d.id ? 'page' : undefined} onClick={() => openFromList(d)}><span className="line-clamp-2 break-words">{String(d.snapshot.intent.title || 'Untitled draft')}</span><small className="mt-1 block font-normal text-zinc-600">{d.state === 'confirmed' ? 'Approved' : 'Draft'} · Revision {d.revision}</small></button></li>)}</ul>}
        </section>
        <details className="border-t border-zinc-200 pt-3">
            <summary className="cursor-pointer rounded-md px-1 py-2 text-sm font-medium text-zinc-700">Create another workspace</summary>
            <div className="mt-2 grid gap-2"><Field label="New workspace name" value={name} onChange={setName} /><button className={button} disabled={!name.trim() || dirty || busy || !!pending} onClick={() => write('workspace', base, 'POST', { name })}>Create workspace</button></div>
        </details>
        <section className="grid gap-2 border-t border-zinc-200 pt-3">
            <h2 className="px-1 text-sm font-medium text-zinc-700">Workspace recovery</h2>
            <p className="px-1 text-xs leading-5 text-zinc-600">A backup includes this workspace’s protocols, drafts, approvals and audit history. It contains private research data. This device’s catalog, local sessions and credentials are not included.</p>
            <button className={`${button} justify-start bg-white ring-1 ring-inset ring-zinc-950/10`} disabled={busy || !!pending} onClick={() => void downloadBackup()}>Download workspace backup</button>
        </section>
    </div>;

    const tabs: { key: View; label: string }[] = [
        { key: 'draft', label: 'Draft' },
        { key: 'protocol', label: 'Protocol' },
        { key: 'audit', label: 'Audit' },
    ];

    return <div className="research-ui min-h-screen overflow-x-clip bg-[#f6f7fa] font-sans text-zinc-950 antialiased">
        <Head title="Research · Nexus Scholar" />
        <header className="sticky top-0 z-30 border-b border-zinc-950/[0.07] bg-white/95 backdrop-blur-md">
            <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 sm:px-6">
                <span aria-hidden="true" className="grid size-8 shrink-0 place-items-center rounded-lg bg-indigo-700 text-sm font-semibold text-white">N</span>
                <strong className="text-[15px] font-semibold tracking-tight">Nexus Scholar</strong>
                <label className="order-last flex min-w-0 basis-full items-center gap-2 text-sm text-zinc-600 sm:order-none sm:ml-auto sm:basis-auto"><span className="sr-only">Workspace</span>
                    <select aria-label="Select workspace" className="min-h-10 min-w-0 max-w-full rounded-lg bg-zinc-100 px-3 text-sm font-medium text-zinc-900 hover:bg-zinc-200/70 sm:max-w-64" disabled={busy} value={workspace} onChange={(e) => selectWorkspace(e.target.value)}><option value="">Select workspace</option>{workspaces.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></label>
                <button ref={reviewsButton} type="button" className={`${button} ml-auto bg-indigo-50 text-indigo-800 sm:ml-0 lg:hidden`} aria-haspopup="dialog" aria-expanded={reviewsOpen} onClick={() => setReviewsOpen(true)}>Reviews</button>
            </div>
        </header>
        <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-6 gap-y-2 px-4 pt-3 sm:px-6">
            <h1 className="sr-only">Research workspace</h1>
            <nav aria-label="Research views" className="flex w-full gap-5 border-b border-zinc-950/10">
                {tabs.map((t) => <button key={t.key} type="button" aria-current={view === t.key ? 'page' : undefined} onClick={() => setView(t.key)}
                    className={`min-h-11 border-b-2 px-1 text-sm font-semibold transition-colors ${view === t.key ? 'border-indigo-700 text-indigo-800' : 'border-transparent text-zinc-600 hover:text-zinc-950'}`}>{t.label}</button>)}
            </nav>
        </div>
        {reviewsOpen && <div className="fixed inset-0 z-40 flex items-start justify-center bg-zinc-900/50 p-4 lg:hidden" onClick={(e) => { if (e.target === e.currentTarget) { setReviewsOpen(false); reviewsButton.current?.focus(); } }}>
            <div ref={drawerPanel} role="dialog" aria-modal="true" aria-label="Reviews and drafts" className="grid max-h-[85vh] w-full max-w-md gap-4 overflow-auto rounded-3xl bg-white p-5 shadow-2xl ring-1 ring-zinc-950/10">
                <div className="flex items-center justify-between"><h2 className="text-base font-semibold tracking-tight text-zinc-950">Reviews</h2>
                <button type="button" className={button} onClick={() => { setReviewsOpen(false); reviewsButton.current?.focus(); }}>Close</button></div>
                {workspacePanels}
            </div>
        </div>}
        <main className={`mx-auto grid max-w-7xl gap-6 px-4 py-6 sm:px-6 ${workspace ? 'lg:grid-cols-[236px_minmax(0,1fr)] lg:gap-10' : ''}`}>
            {workspace && <aside className="hidden min-w-0 lg:block">{workspacePanels}</aside>}
            <div className="grid min-w-0 content-start gap-4">
                {restoreStage === 'restored' && restoreOutcome && <div role="status" className="rounded-2xl bg-emerald-50 p-5 text-emerald-950 ring-1 ring-emerald-600/15"><strong>Restored and verified.</strong> This workspace is now owned by this device as an independent copy. {restoreOutcome.recovery ? 'The previous damaged catalog entry was repointed to the verified copy.' : ''} Opened {restoreOutcome.workspace.name}.</div>}
                {auditLocked && <div role="alert" className="rounded-2xl bg-red-50 p-5 text-red-900 ring-1 ring-red-600/15">Audit integrity failure detected. Editing, preview and authority-changing writes are blocked pending recovery. Your local edits are retained; history remains available in Audit.</div>}
                {error && <div role="alert" className="min-w-0 rounded-2xl bg-red-50 p-5 break-words text-red-900 ring-1 ring-red-600/15">{error}{errorField && draft && <span className="ml-2 inline-block"><button className={button} onClick={() => { setView('draft'); goToSection(fieldTarget); }}>Go to relevant section</button></span>}</div>}
                {pending && <div className="rounded-2xl bg-amber-50 p-5 ring-1 ring-amber-600/15"><p>The last write did not complete successfully. Its exact request and key are retained for retry.</p><button className={`${button} mt-2`} disabled={busy || (pending.kind !== 'workspace' && auditLocked)} onClick={() => void run(pending)}>Retry exact request</button><button className={`${button} ml-2 mt-2`} disabled={busy} onClick={() => { clearPending(); setPreview(null); setAcks([]); }}>Discard retry</button></div>}

                {view === 'audit' && (workspace
                    ? <ResearchAudit key={workspace} workspace={workspace} generation={auditGenerations.current[workspace] ?? 0} verifyDisabled={busy} onVerified={(generation) => { if ((auditGenerations.current[workspace] ?? 0) !== generation) return false; setAuditLocks((locks) => ({ ...locks, [workspace]: false })); return true; }} onFailure={() => { auditGenerations.current[workspace] = (auditGenerations.current[workspace] ?? 0) + 1; setAuditLocks((locks) => ({ ...locks, [workspace]: true })); }} />
                    : <section className={panel}><h2 className="text-base font-semibold tracking-tight text-zinc-950">No workspace selected</h2><p className="mt-2 text-zinc-600">Select or create a workspace to see its audit history.</p>{workspaces.length === 0 && <div className="mt-3 grid max-w-sm gap-2"><Field label="New workspace name" value={name} onChange={setName} /><button className={primary} disabled={!name.trim() || busy || !!pending} onClick={() => write('workspace', base, 'POST', { name })}>Create workspace</button></div>}</section>)}

                {view === 'draft' && <>
                    {!workspace && <section className={panel}><h2 className="text-base font-semibold tracking-tight text-zinc-950">Create your first workspace</h2><p className="mt-2 text-zinc-600">Workspaces keep each review’s drafts, protocol and audit history together.</p>
                        <div className="mt-3 grid max-w-sm gap-2"><Field label="Workspace name" value={name} onChange={setName} /><button className={`${primary} justify-self-start`} disabled={!name.trim() || busy || !!pending} onClick={() => write('workspace', base, 'POST', { name })}>Create workspace</button></div>
                        <div className="mt-6 grid max-w-xl gap-3 border-t border-zinc-200 pt-4">
                            <div><h3 className="text-base font-semibold tracking-tight text-zinc-950">Restore from backup</h3><p className="mt-1 text-sm text-zinc-600">Move a verified workspace from another Nexus installation. Restoring creates an independent local copy and grants this device ownership; it does not change the original installation.</p></div>
                            {restoreStage === 'idle' && <div className="grid gap-2">
                                <label className="grid gap-1.5 text-sm font-medium text-zinc-700">Workspace backup file<input className={input} type="file" accept=".zip,application/zip" disabled={busy} onChange={(e) => setRestoreFile(e.target.files?.[0] ?? null)} /></label>
                                <button className={`${primary} justify-self-start`} disabled={!restoreFile || busy} onClick={() => void inspectRestore()}>Inspect backup</button>
                                <p className="text-xs leading-5 text-amber-800">The package contains private research data and the workspace’s audit history. Only inspect backups you trust.</p>
                            </div>}
                            {restoreStage === 'inspecting' && <p role="status" className="rounded-xl bg-indigo-50 p-3.5 text-sm text-indigo-900">Inspecting the package, checksums, schema, audit chain and protocol bindings…</p>}
                            {restoreStage === 'ready' && restoreInspection && <div className="grid gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.06]">
                                <p className="text-sm font-medium text-emerald-800">✓ Package inspected and verified</p>
                                <dl className="grid gap-2 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                                    <dt className="text-zinc-600">Workspace</dt><dd className="min-w-0 break-words">{restoreInspection.workspace_name}</dd>
                                    <dt className="text-zinc-600">Workspace ID</dt><dd className="min-w-0 break-all font-mono text-xs">{restoreInspection.workspace_id}</dd>
                                    <dt className="text-zinc-600">Snapshot</dt><dd>{new Date(restoreInspection.snapshot_at).toLocaleString()}</dd>
                                    <dt className="text-zinc-600">Historical owner</dt><dd className="min-w-0 break-all font-mono text-xs">{restoreInspection.created_by_actor}</dd>
                                    <dt className="text-zinc-600">Access granted</dt><dd className="min-w-0 break-words">{restoreInspection.access_granted_label}</dd>
                                    <dt className="text-zinc-600">Audit tail</dt><dd>Sequence {restoreInspection.audit_tail_sequence}</dd>
                                </dl>
                                {restoreInspection.recovery && <p className="rounded-lg bg-amber-100 p-3 text-sm text-amber-900">A matching unavailable workspace exists on this device. Its damaged files will be preserved, and the catalog will point to the verified restored copy.</p>}
                                <label className="flex min-w-0 gap-2 text-sm"><input type="checkbox" className="mt-0.5 size-4 shrink-0 accent-zinc-900" checked={restoreAcknowledged} disabled={busy} onChange={(e) => setRestoreAcknowledged(e.target.checked)} /><span>Restore and take local ownership of this independent copy.</span></label>
                                <div className="flex flex-wrap gap-2"><button className={primary} disabled={!restoreAcknowledged || busy} onClick={() => void confirmRestore()}>Restore and take local ownership</button><button className={button} disabled={busy} onClick={resetRestore}>Choose another file</button></div>
                            </div>}
                            {restoreStage === 'restoring' && <p role="status" className="rounded-xl bg-indigo-50 p-3.5 text-sm text-indigo-900">Restoring, verifying the staged workspace and publishing the local ownership grant…</p>}
                            {restoreStage === 'rejected' && <div role="alert" className="grid gap-2 rounded-xl bg-red-50 p-4 text-sm text-red-900 ring-1 ring-red-600/15"><strong>The backup was not restored.</strong><span className="break-words">{restoreMessage || 'The package could not be verified.'}</span><button className={`${button} justify-self-start`} onClick={resetRestore}>Try another backup</button></div>}
                        </div>
                    </section>}
                    {workspace && !draft && <section className={panel}><h2 className="text-base font-semibold tracking-tight text-zinc-950">No draft selected</h2><p className="mt-2 text-zinc-600">Create a Systematic draft, or open one from Reviews.</p>
                        <button className={`${primary} mt-3`} disabled={auditLocked || busy || !!pending} onClick={() => write('create', path, 'POST', { template_id: 'PRISMA_SLR', template_version: '1', snapshot: blank() })}>New Systematic draft</button></section>}
                    {draft && <>
                        <div className="flex min-w-0 flex-wrap items-center gap-3 px-1 pb-2">
                            <h2 ref={draftHeading} tabIndex={-1} className="min-w-0 basis-full break-words text-[clamp(1.55rem,3vw,2.25rem)] leading-tight font-semibold tracking-[-0.035em] text-zinc-950">{reviewTitle}</h2>
                            <span className={`${chip} ${dirty ? 'bg-amber-400/20 text-amber-800 ring-amber-600/20' : 'bg-emerald-500/10 text-emerald-700 ring-emerald-600/20'}`}>{dirty ? '● Unsaved edits' : '✓ Saved'}</span>
                            <span className="text-sm text-zinc-600">Revision {draft.revision} · {receipt ? 'Confirmed as protocol version 1' : draft.state}</span>
                            <span className="ml-auto flex flex-wrap gap-2">
                                {receipt
                                    ? <button className={primary} onClick={() => { pendingFocus.current = 'protocol'; setView('protocol'); }}>View confirmed protocol</button>
                                    : <>
                                        <button className={dirty ? primary : button} disabled={auditLocked || draft.state !== 'draft' || !!draft.review_id || !dirty || busy || !!pending || !!current} onClick={() => write('save', draftPath, 'PATCH', { expected_revision: draft.revision, template_id: draft.template_id, template_version: draft.template_version, snapshot })}>Save draft</button>
                                        {preview && !dirty && preview.draft_revision === draft.revision
                                            ? <button className={primary} disabled={auditLocked || busy || !!pending} onClick={() => { pendingFocus.current = 'protocol'; setView('protocol'); }}>View staged preview</button>
                                            : <button className={dirty ? button : primary} disabled={auditLocked || draft.state !== 'draft' || !!draft.review_id || dirty || busy || !!pending || !!current} onClick={() => void makePreview()}>{busy ? 'Preparing preview…' : 'Review protocol'}</button>}
                                    </>}
                            </span>
                        </div>
                        {current && <section className={`${panel} ring-amber-500/30`}><h2 className="font-semibold">Draft changed elsewhere</h2><p className="mt-1">Your edits are retained. Compare them with revision {current.revision}; reload discards your edits. Keeping your edits is not a merge: the next save replaces all server fields with your version.</p><div className="mt-3 grid min-w-0 gap-2 md:grid-cols-2"><div className="min-w-0"><h3 className="font-medium">Your edits</h3><pre className="max-h-72 min-w-0 overflow-auto whitespace-pre-wrap break-all text-xs">{JSON.stringify(snapshot, null, 2)}</pre></div><div className="min-w-0"><h3 className="font-medium">Server revision</h3><pre className="max-h-72 min-w-0 overflow-auto whitespace-pre-wrap break-all text-xs">{JSON.stringify(current.snapshot, null, 2)}</pre></div></div><button className={`${button} mt-3`} onClick={() => { setPending(null); open(current); }}>Reload server version</button><button className={`${button} ml-2 mt-3`} onClick={() => { setDraft(current); setCurrent(null); setPending(null); }}>Keep my edits on latest revision</button></section>}
                        <nav aria-label="Draft sections" className="sticky top-[106px] z-10 -mx-1 -mt-2 flex gap-1 overflow-x-auto bg-[#f6f7fa]/95 p-1 backdrop-blur-md sm:top-[65px]">
                            {[['review-details', 'Basics'], ['research-questions', 'Questions'], ['inclusion-criteria', 'Eligibility'], ['search-plan', 'Search plan']].map(([target, label]) => <button key={target} type="button" className="min-h-10 shrink-0 rounded-lg px-2.5 text-sm font-medium text-zinc-600 hover:bg-indigo-50 hover:text-indigo-800" onClick={() => goToSection(target)}>{label}</button>)}
                        </nav>
                        <fieldset disabled={auditLocked || busy || !!pending || draft.state !== 'draft' || !!draft.review_id || !!receipt} className="grid min-w-0 gap-4 disabled:opacity-75"><legend className="sr-only">Draft editor</legend>
                        <section id="review-details" tabIndex={-1} className={`${panel} grid gap-4 scroll-mt-40 sm:scroll-mt-32`}><h2 className="text-base font-semibold tracking-tight text-zinc-950">Basics</h2>{[['title', 'Title'], ['lead_researcher', 'Lead researcher'], ['unit_of_analysis', 'Unit of analysis'], ['epistemological_rationale', 'Epistemological rationale'], ['project_slug', 'Project slug']].map(([key, label]) => <Field key={key} label={label} value={text(key)} multiline={key === 'epistemological_rationale'} onChange={(v) => edit(key, v)} />)}</section>
                        <section id="research-questions" tabIndex={-1} className={`${panel} grid gap-4 scroll-mt-40 sm:scroll-mt-32`}><h2 className="text-base font-semibold tracking-tight text-zinc-950">Research questions</h2>{questions.map((q, i) => <fieldset key={q.row_id} className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]"><legend className="font-medium text-zinc-700">Question {i + 1}</legend><Field label="Question" value={q.text} onChange={(v) => updateQuestion(i, { text: v })} /><Field label="Target facet" value={q.target_facet ?? ''} onChange={(v) => updateQuestion(i, { target_facet: v })} /><Field label="Required evidence type" value={q.required_evidence_type ?? ''} onChange={(v) => updateQuestion(i, { required_evidence_type: v })} /><Field label="Synthesis type (optional)" value={q.synthesis_type ?? ''} onChange={(v) => updateQuestion(i, { synthesis_type: v || null })} /><div className="flex flex-wrap gap-2"><button className={button} disabled={i === 0} onClick={() => { const next = [...questions]; [next[i - 1], next[i]] = [next[i], next[i + 1]]; edit('research_questions', next); }}>Move up</button><button className={button} disabled={i === questions.length - 1} onClick={() => { const next = [...questions]; [next[i], next[i + 1]] = [next[i + 1], next[i]]; edit('research_questions', next); }}>Move down</button><button className={button} onClick={() => { if (!window.confirm('Remove this question and its links from all criteria?')) return; setSnapshot((s) => ({ ...s, intent: { ...s.intent, research_questions: questions.filter((_, n) => n !== i), inclusion_criteria: (s.intent.inclusion_criteria ?? []).map((c) => c?.maps_to_rqs?.includes(q.row_id) ? { ...c, maps_to_rqs: c.maps_to_rqs.filter((x) => x !== q.row_id) } : c), exclusion_criteria: (s.intent.exclusion_criteria ?? []).map((c) => c?.maps_to_rqs?.includes(q.row_id) ? { ...c, maps_to_rqs: c.maps_to_rqs.filter((x) => x !== q.row_id) } : c) } })); setPreview(null); }}>Remove</button></div><small className="break-all">Stable ID: {q.row_id}</small></fieldset>)}<button className={`${button} justify-self-start`} onClick={() => edit('research_questions', [...questions, { row_id: id(), text: '' }])}>Add question</button></section>
                        {(['inclusion_criteria', 'exclusion_criteria'] as const).map((key) => <section id={key.replaceAll("_", "-")} tabIndex={-1} className={`${panel} grid gap-4 scroll-mt-40 sm:scroll-mt-32`} key={key}><h2 className="text-base font-semibold tracking-tight text-zinc-950">{key === 'inclusion_criteria' ? 'Inclusion criteria' : 'Exclusion criteria'}</h2>{(intent[key] ?? []).map((c, i) => <fieldset className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]" key={i}><legend className="font-medium text-zinc-700">Criterion {i + 1}</legend><Field label="Criterion" value={c?.criterion ?? ''} onChange={(v) => edit(key, (intent[key] ?? []).map((item, n) => n === i ? { ...item, criterion: v } : item))} />{key === 'exclusion_criteria' && <Field label="Reason category" value={c?.reason_category ?? ''} onChange={(v) => edit(key, (intent[key] ?? []).map((item, n) => n === i ? { ...item, reason_category: v || null } : item))} />}<span className="text-sm font-medium">Links to questions</span>{questions.map((q, n) => <label key={q.row_id} className="flex min-w-0 gap-2 text-sm"><input type="checkbox" className="mt-0.5 size-4 shrink-0 accent-zinc-900" checked={(c?.maps_to_rqs ?? []).includes(q.row_id)} onChange={(e) => edit(key, (intent[key] ?? []).map((item, j) => j === i ? { ...item, maps_to_rqs: e.target.checked ? [...(item?.maps_to_rqs ?? []), q.row_id] : (item?.maps_to_rqs ?? []).filter((x) => x !== q.row_id) } : item))} /><span className="min-w-0 break-words">{n + 1}. {q.text || '(untitled)'}</span></label>)}<button className={`${button} justify-self-start`} onClick={() => edit(key, (intent[key] ?? []).filter((_, n) => n !== i))}>Remove criterion</button></fieldset>)}<button className={`${button} justify-self-start`} onClick={() => edit(key, [...(intent[key] ?? []), { criterion: '', maps_to_rqs: [] }])}>Add criterion</button></section>)}
                        <section id="search-plan" tabIndex={-1} className={`${panel} grid gap-4 scroll-mt-40 sm:scroll-mt-32`}><h2 className="text-base font-semibold tracking-tight text-zinc-950">Search plan</h2>{(intent.core_concepts ?? []).map((c, i) => <fieldset key={i} className="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-950/[0.04]"><legend className="font-medium text-zinc-700">Concept {i + 1}</legend><Field label="Concept" value={c?.concept ?? ''} onChange={(v) => edit('core_concepts', (intent.core_concepts ?? []).map((x, n) => n === i ? { ...x, concept: v } : x))} /><Field label="Synonyms (one per line)" multiline value={(c?.synonyms ?? []).join('\n')} onChange={(v) => edit('core_concepts', (intent.core_concepts ?? []).map((x, n) => n === i ? { ...x, synonyms: v.split('\n') } : x))} /><label className="grid gap-1 text-sm">Synonym operator<select className={input} value={c?.boolean_operator ?? ''} onChange={(e) => edit('core_concepts', (intent.core_concepts ?? []).map((x, n) => n === i ? { ...x, boolean_operator: e.target.value || null } : x))}><option value="">Template default</option><option>OR</option><option>AND</option></select></label><button className={`${button} justify-self-start`} onClick={() => edit('core_concepts', (intent.core_concepts ?? []).filter((_, n) => n !== i))}>Remove concept</button></fieldset>)}<button className={`${button} justify-self-start`} onClick={() => edit('core_concepts', [...(intent.core_concepts ?? []), { concept: '', synonyms: [] }])}>Add concept</button>
                            <Field label="Target databases (one per line)" multiline value={((intent.target_databases as string[] | undefined) ?? []).join('\n')} onChange={(v) => edit('target_databases', v.split('\n'))} />
                            {(['start_year', 'end_year'] as const).map((k) => <label key={k} className="grid gap-1 text-sm">{k === 'start_year' ? 'Start year' : 'End year'}<input className={input} type="number" value={typeof intent[k] === 'number' ? String(intent[k]) : ''} onChange={(e) => edit(k, e.target.value ? Number(e.target.value) : undefined)} /></label>)}
                            <label className="grid gap-1 text-sm">Language scope<select className={input} value={intent.language_scope?.mode ?? 'default'} onChange={(e) => edit('language_scope', e.target.value === 'default' ? undefined : e.target.value === 'unrestricted' ? { mode: 'unrestricted' } : { mode: 'restricted', languages: ['en'] })}><option value="default">Inherit template default</option><option value="unrestricted">No language restriction</option><option value="restricted">Restricted languages</option></select></label>
                            {intent.language_scope?.mode === 'restricted' && <Field label="Language codes (one per line)" multiline value={(intent.language_scope.languages ?? []).join('\n')} onChange={(v) => edit('language_scope', { mode: 'restricted', languages: v.split('\n') })} />}
                        </section>
                        </fieldset>
                    </>}
                </>}

                {view === 'protocol' && <>
                    {!draft && <section className={panel}><h2 className="text-base font-semibold tracking-tight text-zinc-950">No draft selected</h2><p className="mt-2 text-zinc-600">Open a draft in Reviews, then review its protocol here.</p><button className={`${button} mt-3`} onClick={() => setView('draft')}>Go to Draft</button></section>}
                    {draft && !preview && !receipt && <section className={panel}><h2 ref={protocolHeading} tabIndex={-1} className="text-base font-semibold tracking-tight text-zinc-950 outline-none">Protocol preview</h2>
                        <p className="mt-2 text-zinc-600">No preview yet. Save the draft, then choose <strong>Review protocol</strong> in Draft to see the server-compiled preview here before you confirm anything.</p>
                        <p className="mt-2 text-sm text-zinc-600">Saved revision {draft.revision}{dirty ? ' · unsaved edits present — save first' : ''}</p>
                        <div className="mt-3 flex flex-wrap gap-2"><button className={button} onClick={() => setView('draft')}>Go to Draft</button>
                        <button className={primary} disabled={auditLocked || dirty || busy || !!pending || !!current} onClick={() => void makePreview()}>Review protocol</button></div></section>}
                    {draft && preview && !receipt && <section className={`${panel} grid gap-5`} aria-labelledby="protocol-heading">
                        <div className="grid min-w-0 gap-2">
                            <p className="flex flex-wrap items-center gap-2"><span className={`${chip} bg-amber-400/20 text-amber-800 ring-amber-600/20`}>{preview.status || 'Planned, not run'}</span><span className="text-sm text-zinc-600">Preview expires at {new Date(preview.expires_at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}</span></p>
                            <h2 id="protocol-heading" ref={protocolHeading} tabIndex={-1} className="min-w-0 max-w-[36ch] break-words text-[clamp(1.65rem,3.2vw,2.4rem)] leading-tight font-semibold tracking-[-0.035em]">{reviewTitle}</h2>
                            <p className="text-sm text-zinc-600">Draft revision {preview.draft_revision}</p>
                        </div>
                        {previewStale && <div role="status" className="min-w-0 rounded-2xl bg-amber-50 p-5 ring-1 ring-amber-600/15"><strong>This preview is out of date.</strong><p className="mt-1">It was made from revision {preview.draft_revision}{dirty ? ' and you have unsaved edits' : `, but the saved draft is now revision ${draft.revision}`}. Preview the latest saved revision before confirming.</p>
                            <button className={`${button} mt-2`} onClick={() => setView('draft')}>Back to Draft</button>
                            <button className={`${primary} ml-2 mt-2`} disabled={auditLocked || dirty || busy || !!pending || !!current} onClick={() => void makePreview()}>Preview latest revision</button>
                            {dirty && <span className="ml-2 text-sm">Save your edits first, then preview again.</span>}</div>}
                        {previewDoc
                            ? <ReadableProtocol doc={previewDoc} languageOrigin={preview.effective?.[0]?.origin} languageLabel={preview.effective?.[0]?.label} />
                            : <p role="alert" className="text-red-700">The readable protocol could not be prepared from this preview. The exact bytes remain in Technical details below.</p>}
                        {querySummary && <section className="grid min-w-0 gap-2"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Query summary</h3><p className="min-w-0 break-words rounded-lg bg-zinc-50 p-3 font-mono text-sm">{querySummary}</p></section>}
                        {(preview.warnings ?? []).length > 0 && <section className="grid min-w-0 gap-2"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Warnings</h3><ul className="grid gap-1">{(preview.warnings).map((w, i) => <li key={i} role="status" className="min-w-0 break-words rounded-xl bg-amber-50 p-3.5 text-sm ring-1 ring-amber-600/15">{w}</li>)}</ul></section>}
                        <section className="grid min-w-0 gap-3 border-t border-zinc-950/[0.06] pt-4"><h3 className="text-base font-semibold tracking-tight text-zinc-950">Confirm this protocol</h3>
                            <p className="text-sm text-zinc-600">Confirming creates the immutable protocol version 1. It does not run a search.</p>
                            {(preview.required_acknowledgments ?? []).map((code) => <label key={code} className="flex min-w-0 gap-2"><input type="checkbox" className="mt-0.5 size-4 shrink-0 accent-zinc-900" disabled={busy || !!pending || previewStale} checked={acks.includes(code)} onChange={(e) => setAcks(e.target.checked ? [...acks, code] : acks.filter((x) => x !== code))} /><span className="min-w-0">{ackLabels[code] ?? `I acknowledge ${code}`}</span></label>)}
                            <div><button className={primary} disabled={auditLocked || previewStale || dirty || busy || !!pending || !!current || draft.state !== 'draft' || !!draft.review_id || acks.length !== (preview.required_acknowledgments ?? []).length} onClick={() => write('confirm', `${draftPath}/confirmations`, 'POST', { preview_id: preview.preview_id, fingerprint: preview.fingerprint, acknowledgments: preview.required_acknowledgments ?? [] })}>Confirm immutable protocol</button></div>
                        </section>
                        <TechnicalDetails bytes={preview.canonical_bytes} bytesLabel="Canonical protocol bytes (base64)" rows={[
                            { key: 'fingerprint', label: 'Fingerprint', value: preview.fingerprint },
                            { key: 'preview', label: 'Preview ID', value: preview.preview_id },
                            { key: 'encoding', label: 'Encoding profile', value: preview.encoding_profile ?? '—' },
                            { key: 'revision', label: 'Draft revision', value: String(preview.draft_revision) },
                            { key: 'template', label: 'Template', value: `${preview.template_id ?? ''} ${preview.template_version ?? ''}`.trim() || '—' },
                            { key: 'compiler', label: 'Compiler', value: preview.compiler_version ?? '—' },
                            { key: 'expires', label: 'Expires', value: preview.expires_at },
                        ]} />
                    </section>}
                    {draft && receipt && <section className={`${panel} grid gap-5`} aria-labelledby="protocol-heading">
                        <div className="grid min-w-0 gap-2">
                            <p className="flex flex-wrap items-center gap-2"><span className={`${chip} bg-emerald-500/10 text-emerald-700 ring-emerald-600/20`}>✓ Approved</span><span className={`${chip} bg-amber-400/20 text-amber-800 ring-amber-600/20`}>{readback?.status || 'Planned, not run'}</span></p>
                            <h2 id="protocol-heading" ref={protocolHeading} tabIndex={-1} className="min-w-0 max-w-[36ch] break-words text-[clamp(1.65rem,3.2vw,2.4rem)] leading-tight font-semibold tracking-[-0.035em]">{reviewTitle}</h2>
                            <p className="text-sm text-zinc-600">Protocol version {receipt.protocol_version} · Draft revision {String(receipt.draft_revision ?? draft.revision)}</p>
                        </div>
                        {readbackDoc
                            ? <ReadableProtocol doc={readbackDoc} languageOrigin={readback?.receipt ? snapshotLanguageOrigin : undefined} />
                            : readback
                                ? <p role="alert" className="text-red-700">The readable protocol could not be prepared from the stored bytes. The exact bytes remain in Technical details below.</p>
                                : <div><p className="text-zinc-600">Loading the stored protocol…</p><button className={`${button} mt-2`} onClick={() => void retryReadback(receipt)}>Retry read-back</button></div>}
                        <section className="flex min-w-0 flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4">
                            <div><h3 className="text-base font-semibold text-zinc-950">Approval recorded</h3><p className="mt-1 text-sm text-zinc-600">View the approval event in the workspace history.</p></div>
                            <button type="button" className={`${button} bg-indigo-50 text-indigo-800`} onClick={() => setView('audit')}>View audit history</button>
                        </section>
                        <TechnicalDetails bytes={readback?.canonical_bytes} bytesLabel="Canonical protocol bytes (base64)" rows={[
                            { key: 'fingerprint', label: 'Fingerprint', value: readback?.fingerprint ?? String(receipt.fingerprint ?? '') },
                            { key: 'encoding', label: 'Encoding profile', value: readback?.encoding_profile ?? String(receipt.encoding_profile ?? '—') },
                            { key: 'preview', label: 'Preview ID', value: String(receipt.preview_id ?? '—') },
                            { key: 'draftdigest', label: 'Draft digest', value: String(receipt.draft_digest ?? '—') },
                            { key: 'review', label: 'Review ID', value: String(receipt.review_id ?? '—') },
                            { key: 'event', label: 'Event ID', value: String(receipt.event_id ?? '—') },
                            { key: 'receipt', label: 'Receipt ID', value: String(receipt.receipt_id ?? '—') },
                            { key: 'actor', label: 'Approving actor ID', value: String(receipt.actor_id ?? '—') },
                            { key: 'acks', label: 'Acknowledgment codes', value: fmt(receipt.acknowledgments) },
                        ]} />
                    </section>}
                </>}
            </div>
        </main>
    </div>;
}
