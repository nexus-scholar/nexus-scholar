export type Question = {
    row_id: string;
    text: string;
    target_facet?: string;
    required_evidence_type?: string;
    synthesis_type?: string | null;
};
export type Criterion = { criterion?: string; maps_to_rqs?: string[] | null; reason_category?: string | null };
export type Concept = { concept?: string; synonyms?: string[] | null; boolean_operator?: string | null };
export type Intent = Record<string, unknown> & {
    research_questions?: Question[];
    inclusion_criteria?: (Criterion | null)[] | null;
    exclusion_criteria?: (Criterion | null)[] | null;
    core_concepts?: (Concept | null)[] | null;
    language_scope?: { mode: string; languages?: string[] };
};
export type Snapshot = { intent: Intent; field_origins: Record<string, string> };
export type Draft = {
    id: string;
    revision: number;
    state: string;
    snapshot: Snapshot;
    template_id: string;
    template_version: string;
    review_id?: string;
};
export type Workspace = { id: string; name: string };
export type EffectiveField = {
    path: string;
    value: { mode?: string; languages?: string[] };
    origin?: string;
    label?: string;
};
export type Preview = {
    preview_id: string;
    fingerprint: string;
    draft_revision: number;
    required_acknowledgments: string[];
    effective: EffectiveField[];
    search_plan: { concepts?: Concept[]; query_summary?: string };
    question_references: unknown;
    warnings: string[];
    expires_at: string;
    canonical_bytes: string;
    encoding_profile?: string;
    template_id?: string;
    template_version?: string;
    compiler_version?: string;
    status: string;
};
export type Receipt = { review_id: string; protocol_version: number; fingerprint: string; [key: string]: unknown };
export type Readback = {
    receipt: Receipt;
    canonical_bytes: string;
    fingerprint: string;
    encoding_profile: string;
    status: string;
};
export type RestoreInspection = {
    restore_id: string;
    workspace_id: string;
    workspace_name: string;
    snapshot_at: string;
    schema_version: number;
    created_by_actor: string;
    previous_owner: string;
    manifest_digest: string;
    package_digest: string;
    snapshot_digest: string;
    audit_tail_sequence: number;
    audit_tail_hash: string;
    recovery: boolean;
    receiving_actor: string;
    requires: string;
    access_granted_label: string;
};
export type RestoreStatus = RestoreInspection & {
    state: string;
    workspace: Workspace;
    recovery_event_id: string;
    granted_to: string;
};
export type Pending = {
    path: string;
    method: string;
    body: string;
    key: string;
    kind: 'workspace' | 'create' | 'save' | 'confirm';
    workspace?: string;
};
export type FieldRef = { field: string; row_id?: string; index?: number };
export type ProposalValue = {
    title?: string;
    question?: Question;
    criterion?: Criterion;
    concept?: Concept;
    term?: string;
    language_scope?: { mode: string; languages?: string[] };
};
export type AssessedProposal = {
    id: string;
    operation: string;
    target: FieldRef;
    value: ProposalValue;
    rationale: string;
    assumptions?: string[];
    evidence_ids?: string[];
    material: boolean;
    status: string;
    block_reason?: string;
};
export type AssistanceOutput = {
    contract_version: number;
    clarifications?: string[];
    warnings?: string[];
    proposals?: AssessedProposal[];
    issues?: { index: number; proposal_id?: string; code: string; field?: string; message: string }[];
};
export type AssistanceDecisionRecord = {
    proposal_id: string;
    provider_id?: string;
    run_id: string;
    action: string;
    edited_value?: ProposalValue;
    base_revision: number;
    applied_revision?: number;
    provider: string;
    model: string;
    prompt_version: string;
    created_at: string;
};
export type AssistanceRun = {
    id: string;
    draft_id: string;
    base_revision: number;
    status: string;
    provider: string;
    model: string;
    prompt_version: string;
    request: { brief?: string; selected_fields?: FieldRef[]; locked_fields?: FieldRef[] };
    output?: AssistanceOutput;
    failure?: string;
    decisions?: AssistanceDecisionRecord[];
    created_at: string;
    updated_at: string;
    finished_at?: string;
};
export type AssistanceReceipt = {
    receipt_id: string;
    draft_id: string;
    run_id: string;
    base_revision: number;
    applied_revision: number;
    current_revision: number;
    provider: string;
    model: string;
    prompt_version: string;
    decisions: {
        proposal_id: string;
        run_id: string;
        provider: string;
        model: string;
        prompt_version: string;
        base_revision: number;
        decision: string;
        applied_revision?: number;
    }[];
    applied_at: string;
};
export type CorpusRecord = {
    id: string;
    source_id: string;
    position: number;
    title?: string | null;
    authors: string[];
    first_author_surname?: string | null;
    year?: number | null;
    doi_original?: string | null;
    doi_normalized?: string | null;
    pubmed_id?: string | null;
    abstract?: string | null;
};
export type CorpusDiagnostic = { line: number; code: string; message: string };
export type CorpusSource = {
    id: string;
    review_id: string;
    label: string;
    format: string;
    file_name: string;
    sha256: string;
    byte_size: number;
    staging_seq: number;
    created_by: string;
    created_at: string;
    record_count: number;
    records: CorpusRecord[];
    diagnostics: CorpusDiagnostic[];
};
export type CorpusStudy = {
    id?: string;
    representative_record_id: string;
    display_abstract?: string | null;
    rule: string;
    records: CorpusRecord[];
};
export type CorpusPreview = { record_count: number; study_count: number; studies: CorpusStudy[] };
export type CorpusSnapshot = {
    id: string;
    review_id: string;
    protocol_fingerprint: string;
    protocol_version: number;
    dedup_algorithm_version: string;
    record_count: number;
    study_count: number;
    fingerprint: string;
    created_by: string;
    created_at: string;
    studies: CorpusStudy[];
};
export type ScreeningEvent = {
    id: string;
    batch_id: string;
    study_id: string;
    seat: string;
    actor: string;
    kind: string;
    outcome: string;
    reason_code?: string | null;
    note?: string | null;
    supersedes_id?: string | null;
    parent_ids?: string[];
    decided_at: string;
    created_at: string;
};
export type ScreeningStudy = {
    id: string;
    title?: string | null;
    abstract?: string | null;
    year?: number | null;
    authors: string[];
    own_head?: ScreeningEvent | null;
    heads?: ScreeningEvent[];
    events?: ScreeningEvent[];
    adjudication?: ScreeningEvent | null;
    conflict?: boolean;
    disagreement?: boolean;
};
export type ScreeningBatch = {
    id: string;
    snapshot_id: string;
    review_id: string;
    protocol_fingerprint: string;
    snapshot_fingerprint: string;
    batch_sha256: string;
    created_by: string;
    created_at: string;
    studies?: ScreeningStudy[];
};
export type ScreeningFinal = { study_id: string; outcome: string; source: string; parent_event_ids: string[] };
export type ScreeningCollection = {
    id: string;
    batch_id: string;
    finals: ScreeningFinal[];
    data_digest: string;
    created_by: string;
    created_at: string;
};
export type CollectRefusal = { study_id: string; reason: string; message: string };
export type Problem = {
    code?: string;
    field?: string;
    message?: string;
    current_revision?: number;
    reasons?: CollectRefusal[];
    protocol_fingerprint?: string;
    snapshot_fingerprint?: string;
};
export type View = 'draft' | 'protocol' | 'corpus' | 'screening' | 'audit' | 'settings';
export type KeyStatus = { configured: boolean; source: string };
export type LLMProviderSettings = { base_url: string; model: string; api_key: KeyStatus };
export type Settings = {
    contact_email: string;
    discovery: { openalex_api_key: KeyStatus; semantic_scholar_api_key: KeyStatus };
    llm: Record<string, LLMProviderSettings>;
    general: { default_seat: string };
};
export type LLMProviderPatch = { base_url?: string; model?: string; api_key?: string };
export type SettingsPatch = {
    contact_email?: string;
    discovery?: { openalex_api_key?: string; semantic_scholar_api_key?: string };
    llm?: { openai_compatible?: LLMProviderPatch; anthropic?: LLMProviderPatch; gemini?: LLMProviderPatch };
    general?: { default_seat?: string };
    clear_keys?: string[];
};
export const settingsPath = '/api/v1/research/settings';
export function getSettings(): Promise<Settings> {
    return request<Settings>(settingsPath);
}
export function updateSettings(patch: SettingsPatch): Promise<Settings> {
    return request<Settings>(settingsPath, 'PUT', JSON.stringify(patch));
}

export const base = '/api/v1/research/workspaces';

export function xsrfToken(): string {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    if (!cookie) throw new Error('CSRF token missing. Relaunch Nexus.');
    return decodeURIComponent(cookie.slice('XSRF-TOKEN='.length));
}

export async function problem(response: Response): Promise<Error & { detail?: Problem }> {
    const data = await response.json().catch(() => ({}));
    const error = new Error(data.detail?.message || `Request failed (${response.status}).`) as Error & {
        detail?: Problem;
    };
    error.detail = data.detail;
    return error;
}

export async function request<T>(path: string, method = 'GET', body?: string, key?: string): Promise<T> {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (body !== undefined) {
        headers['Content-Type'] = 'application/json';
        headers['X-XSRF-TOKEN'] = xsrfToken();
    }
    if (key) headers['Idempotency-Key'] = key;
    const response = await fetch(path, { method, headers, body, credentials: 'same-origin', cache: 'no-store' });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) {
        const error = new Error(data.detail?.message || `Request failed (${response.status}).`) as Error & {
            detail?: Problem;
        };
        error.detail = data.detail;
        throw error;
    }
    return data as T;
}
