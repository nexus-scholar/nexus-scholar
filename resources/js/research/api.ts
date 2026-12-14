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
    digest?: string;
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
    request: { brief?: string; selected_fields?: FieldRef[]; locked_fields?: FieldRef[]; evidence_ids?: string[] };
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
export type AssistancePromptInput = {
    brief: string;
    selected_fields?: FieldRef[];
    locked_fields?: FieldRef[];
    evidence_ids?: string[];
};
export type AssistancePrompt = { prompt: string; version: string };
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
    reason_code?: string;
    changes?: string[];
    details?: Record<string, unknown>;
};
export type View =
    | 'draft'
    | 'protocol'
    | 'discovery'
    | 'chase'
    | 'recon'
    | 'corpus'
    | 'screening'
    | 'audit'
    | 'settings';
export type KeyStatus = { configured: boolean; source: string };
export type AIConnection = {
    id: string;
    name: string;
    kind: string;
    base_url: string;
    model: string;
    api_key: KeyStatus;
};
export type AIStatus = {
    connections: AIConnection[];
    active_id: string;
    available: boolean;
    reason: string;
    provider: string;
    model: string;
};
export type Settings = {
    contact_email: string;
    discovery: { openalex_api_key: KeyStatus; semantic_scholar_api_key: KeyStatus };
    general: { default_seat: string };
    ai: AIStatus;
};
export type SettingsPatch = {
    contact_email?: string;
    discovery?: { openalex_api_key?: string; semantic_scholar_api_key?: string };
    general?: { default_seat?: string };
    clear_keys?: string[];
};
export type AIProviderGroup = 'local' | 'cloud' | 'organization' | 'custom';
export type AIProviderPreset = {
    id: string;
    label: string;
    group: AIProviderGroup;
    kind: string;
    base_url: string;
    key_required: boolean;
    key_hint: string;
    docs_url: string;
    notes: string;
    models: string[];
};
export type AIProviderCatalog = { items: AIProviderPreset[] };
export type AIConnectionInput = {
    id?: string;
    name: string;
    kind: string;
    base_url: string;
    model: string;
    api_key?: string;
    clear_api_key?: boolean;
};
export type AIModelDiscoveryInput = {
    id?: string;
    kind?: string;
    base_url?: string;
    api_key?: string;
};
export type ProviderTestError = { code: string; message: string };
export type ProviderTestResult = {
    available: boolean;
    provider: string;
    model: string;
    latency_ms: number;
    error: ProviderTestError | null;
};
export type AIModelDiscovery = { models: string[]; error: ProviderTestError | null };
export const settingsPath = '/api/v1/research/settings';
export function getSettings(): Promise<Settings> {
    return request<Settings>(settingsPath);
}
export function updateSettings(patch: SettingsPatch): Promise<Settings> {
    return request<Settings>(settingsPath, 'PUT', JSON.stringify(patch));
}
export function listAIProviders(): Promise<AIProviderCatalog> {
    return request<AIProviderCatalog>(`${settingsPath}/ai/providers`);
}
export function saveAIConnection(input: AIConnectionInput): Promise<Settings> {
    return request<Settings>(`${settingsPath}/ai/connections`, 'PUT', JSON.stringify(input));
}
export function deleteAIConnection(id: string): Promise<Settings> {
    return request<Settings>(`${settingsPath}/ai/connections/${encodeURIComponent(id)}`, 'DELETE');
}
export function activateAIConnection(id: string): Promise<Settings> {
    return request<Settings>(`${settingsPath}/ai/connections/${encodeURIComponent(id)}/activation`, 'POST', '{}');
}
export function discoverAIModels(input: AIModelDiscoveryInput): Promise<AIModelDiscovery> {
    return request<AIModelDiscovery>(`${settingsPath}/ai/models`, 'POST', JSON.stringify(input));
}
export function testProviderConnection(id?: string): Promise<ProviderTestResult> {
    return request<ProviderTestResult>(`${settingsPath}/provider-tests`, 'POST', JSON.stringify(id ? { id } : {}));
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

export function renderAssistancePrompt(
    workspace: string,
    draft: string,
    input: AssistancePromptInput,
): Promise<AssistancePrompt> {
    return request<AssistancePrompt>(
        `${base}/${encodeURIComponent(workspace)}/drafts/${encodeURIComponent(draft)}/assistance-prompts`,
        'POST',
        JSON.stringify(input),
    );
}

export type DiscoveryCapabilities = {
    search: boolean;
    boolean_operators: boolean;
    fielded_search: boolean;
    year_range: boolean;
    language_filter: boolean;
    open_access_filter: boolean;
    cursor_paging: boolean;
    resolve_by_doi: boolean;
    references?: boolean;
    citations?: boolean;
    max_page_size: number;
    max_records: number;
};
export type DiscoveryProvider = {
    key: string;
    label: string;
    version: string;
    available: boolean;
    disabled_reason?: string;
    purposes: string[];
    credential: string;
    capabilities: DiscoveryCapabilities;
};
export type DiscoveryProviderList = { items: DiscoveryProvider[]; live: boolean };
export type DiscoveryScope = { kind: string; id: string };
export type DiscoveryConcept = { terms: string[]; operator?: string };
export type DiscoveryQuery = {
    concepts?: DiscoveryConcept[];
    from_year?: number;
    to_year?: number;
    languages?: string[];
    open_access?: boolean;
};
export type DiscoveryOptions = {
    scope: DiscoveryScope;
    purpose: string;
    providers?: string[];
    query?: DiscoveryQuery;
    limit?: number;
    page_size?: number;
};
export type DiscoveryParam = { name: string; value: string };
export type DiscoveryTranslatedQuery = {
    provider: string;
    query: string;
    params: DiscoveryParam[];
    applied: string[];
    unapplied?: string[];
    notes?: string[];
};
export type DiscoveryPlannedLeg = {
    provider: string;
    label: string;
    skipped?: boolean;
    skip_reason?: string;
    cap: number;
    cap_source: string;
    page_size: number;
    translated: DiscoveryTranslatedQuery;
};
export type DiscoveryPlan = {
    purpose: string;
    query: DiscoveryQuery & { concepts: DiscoveryConcept[] };
    query_text: string;
    legs: DiscoveryPlannedLeg[];
    warnings: string[];
    digest: string;
};
export type DiscoveryPlanView = {
    scope: DiscoveryScope;
    scope_digest: string;
    purpose: string;
    derived: boolean;
    plan: DiscoveryPlan;
    warnings: string[];
};
export type DiscoveryProviderError = {
    provider: string;
    code: string;
    status?: number;
    message: string;
    retryable?: boolean;
};
export type DiscoveryLeg = {
    provider: string;
    status: string;
    cap: number;
    cap_source: string;
    page_size: number;
    fetched: number;
    reported_total?: number;
    translated: DiscoveryTranslatedQuery;
    notes?: string[];
    error?: DiscoveryProviderError;
    started_at?: string;
    finished_at?: string;
};
export type DiscoveryRecord = {
    provider: string;
    provider_id: string;
    title: string;
    doi?: string;
    year?: number;
    authors: string[];
    abstract?: string;
    venue?: string;
    type?: string;
    open_access: boolean;
    url?: string;
    duplicate?: boolean;
    duplicate_of?: string;
};
export type DiscoveryRun = {
    id: string;
    scope: DiscoveryScope;
    scope_digest: string;
    purpose: string;
    status: string;
    plan: DiscoveryPlan;
    legs: DiscoveryLeg[];
    records?: DiscoveryRecord[];
    records_truncated?: boolean;
    record_count: number;
    duplicate_count: number;
    error?: string;
    created_at: string;
    finished_at?: string;
    replayed?: boolean;
};
export type DiscoveryRunList = { items: DiscoveryRun[] };
export type DiscoveryRecordPage = {
    items: DiscoveryRecord[];
    total: number;
    offset: number;
    limit: number;
};

export function discoveryBase(workspace: string): string {
    return `${base}/${workspace}/discovery`;
}

export function listDiscoveryProviders(workspace: string): Promise<DiscoveryProviderList> {
    return request<DiscoveryProviderList>(`${discoveryBase(workspace)}/providers`);
}

export function planDiscovery(workspace: string, options: DiscoveryOptions): Promise<DiscoveryPlanView> {
    return request<DiscoveryPlanView>(`${discoveryBase(workspace)}/plans`, 'POST', JSON.stringify(options));
}

export function startDiscovery(workspace: string, options: DiscoveryOptions, key: string): Promise<DiscoveryRun> {
    return request<DiscoveryRun>(`${discoveryBase(workspace)}/runs`, 'POST', JSON.stringify(options), key);
}

export function cancelDiscovery(workspace: string, run: string): Promise<DiscoveryRun> {
    return request<DiscoveryRun>(`${discoveryBase(workspace)}/runs/${run}/cancellations`, 'POST', '{}');
}

export function listDiscoveryRuns(workspace: string, scopeID: string): Promise<DiscoveryRunList> {
    return request<DiscoveryRunList>(`${discoveryBase(workspace)}/runs?scope_id=${encodeURIComponent(scopeID)}`);
}

export function getDiscoveryRun(workspace: string, run: string, records = true): Promise<DiscoveryRun> {
    return request<DiscoveryRun>(`${discoveryBase(workspace)}/runs/${run}${records ? '' : '?records=0'}`);
}

export function discoveryRecords(
    workspace: string,
    run: string,
    offset = 0,
    limit = 100,
): Promise<DiscoveryRecordPage> {
    return request<DiscoveryRecordPage>(`${discoveryBase(workspace)}/runs/${run}/records?offset=${offset}&limit=${limit}`);
}

export function handOffDiscoveryRun(
    workspace: string,
    review: string,
    run: string,
    label: string,
    key: string,
): Promise<CorpusSource & { discovery_run_id?: string }> {
    return request<CorpusSource & { discovery_run_id?: string }>(
        `${base}/${workspace}/reviews/${review}/corpus/discovery-runs`,
        'POST',
        JSON.stringify({ discovery_run_id: run, label }),
        key,
    );
}

export type ChaseSeed = { doi?: string; provider_id?: string };
export type ChaseInput = {
    scope: DiscoveryScope;
    seeds: ChaseSeed[];
    providers?: string[];
    directions?: string[];
    from_year?: number;
    to_year?: number;
    per_leg_cap?: number;
    limit?: number;
    page_size?: number;
};
export type ChaseLegRef = { provider: string; direction: string; seed: ChaseSeed };
export type ChaseLeg = {
    provider: string;
    direction: string;
    seed: ChaseSeed;
    from_year?: number;
    to_year?: number;
    status: string;
    skip_reason?: string;
    failure_reason?: string;
    error?: DiscoveryProviderError;
    cap?: number;
    cap_source?: string;
    fetched: number;
    reported_total?: number;
    bounded: boolean;
    capped: boolean;
    warnings?: string[];
};
export type ChaseCandidate = { record: DiscoveryRecord; legs: ChaseLegRef[]; merged?: number };
export type ChaseEndpoint = { provider: string; provider_id: string; doi?: string };
export type ChaseEdge = { from: ChaseEndpoint; to: ChaseEndpoint; leg: ChaseLegRef };
export type ChaseRun = {
    id: string;
    scope: DiscoveryScope;
    scope_digest: string;
    purpose: string;
    lineage: string;
    status: string;
    aggregate_status?: string;
    options: ChaseInput;
    legs: ChaseLeg[];
    candidates?: ChaseCandidate[];
    edges?: ChaseEdge[];
    leg_count: number;
    candidate_count: number;
    edge_count: number;
    excluded_count: number;
    candidates_truncated?: boolean;
    edges_truncated?: boolean;
    warnings: string[];
    error?: string;
    cancelled_at?: string;
    created_at: string;
    finished_at?: string;
    replayed?: boolean;
};
export type ChaseRunList = { items: ChaseRun[] };
export type ChaseCandidatePage = { items: ChaseCandidate[]; total: number; offset: number; limit: number };
export type ChaseEdgePage = { items: ChaseEdge[]; total: number; offset: number; limit: number };

export function chaseBase(workspace: string): string {
    return `${discoveryBase(workspace)}/chases`;
}

export function startChase(workspace: string, input: ChaseInput, key: string): Promise<ChaseRun> {
    return request<ChaseRun>(chaseBase(workspace), 'POST', JSON.stringify(input), key);
}

export function listChases(workspace: string, scopeID: string): Promise<ChaseRunList> {
    return request<ChaseRunList>(`${chaseBase(workspace)}?scope_id=${encodeURIComponent(scopeID)}`);
}

export function getChase(workspace: string, chase: string, content = true): Promise<ChaseRun> {
    return request<ChaseRun>(`${chaseBase(workspace)}/${chase}${content ? '' : '?content=0'}`);
}

export function cancelChase(workspace: string, chase: string): Promise<ChaseRun> {
    return request<ChaseRun>(`${chaseBase(workspace)}/${chase}/cancellations`, 'POST', '{}');
}

export function chaseCandidates(
    workspace: string,
    chase: string,
    offset = 0,
    limit = 100,
): Promise<ChaseCandidatePage> {
    return request<ChaseCandidatePage>(`${chaseBase(workspace)}/${chase}/candidates?offset=${offset}&limit=${limit}`);
}

export function chaseEdges(workspace: string, chase: string, offset = 0, limit = 100): Promise<ChaseEdgePage> {
    return request<ChaseEdgePage>(`${chaseBase(workspace)}/${chase}/edges?offset=${offset}&limit=${limit}`);
}

export type ReconScope = {
    topic: string;
    year_min?: number;
    year_max?: number;
    languages: string[];
    lineage_id: string;
};
export type ReconPoolGate = { n_docs: number; sufficient: boolean; label: string; threshold: number };
export type ReconPool = {
    id: string;
    fingerprint: string;
    record_count: number;
    source_discovery_run_id: string;
    source_data_digest: string;
    scope: ReconScope;
    gate: ReconPoolGate;
};
export type ReconMicroTerm = { term: string; freq: number; anchor_dois: string[] };
export type ReconSchool = { label: string; n: number; anchor_dois: string[] };
export type ReconTopic = { label: string; n: number; score: number | null; anchor_dois: string[] };
export type ReconPayload = {
    version: string;
    lexicon_version: string;
    lineage_id: string;
    micro_taxonomy: ReconMicroTerm[];
    metrics: Record<string, number>;
    datasets: Record<string, number>;
    schools: ReconSchool[];
    topics: ReconTopic[];
    qei?: number;
};
export type ReconDirection = {
    label: string;
    concept: string;
    anchor_dois: string[];
    observed_in: number;
    detail: string;
    source: string;
    grounded: boolean;
};
export type ReconEvidence = { hits: number; observed_in: number; anchor_dois: string[] };
export type ReconSession = {
    id: string;
    draft_id: string;
    draft_revision: number;
    status: string;
    pool: ReconPool;
    payload?: ReconPayload;
    payload_digest?: string;
    distiller_version?: string;
    distilled_at?: string;
    directions: ReconDirection[];
    created_by: string;
    created_at: string;
    superseded_at?: string;
    replayed?: boolean;
};
export type ReconSessionInput = { draft_id: string; draft_revision: number; discovery_run_id: string };
export type ReconBinding = {
    id: string;
    draft_id: string;
    draft_revision: number;
    session_id: string;
    pool_id: string;
    pool_fingerprint: string;
    payload_digest: string;
    choice: string;
    direction: ReconDirection;
    accept_thin_pool: boolean;
    anchors: string[];
    anchored_terms: Record<string, string[]>;
    term_evidence: Record<string, ReconEvidence>;
    scope: ReconScope;
    base_updated_at?: string;
    status: string;
    created_by: string;
    created_at: string;
    superseded_at?: string;
    stale?: boolean;
    stale_code?: string;
    stale_reason?: string;
};
export type ReconBindingInput = {
    direction?: string;
    own?: string;
    skip?: boolean;
    accept_thin_pool?: boolean;
    base_updated_at?: string;
};

export function reconBase(workspace: string): string {
    return `${base}/${workspace}/recon`;
}

export function freezeReconSession(workspace: string, input: ReconSessionInput): Promise<ReconSession> {
    return request<ReconSession>(`${reconBase(workspace)}/sessions`, 'POST', JSON.stringify(input));
}

export function getReconSession(workspace: string, session: string): Promise<ReconSession> {
    return request<ReconSession>(`${reconBase(workspace)}/sessions/${session}`);
}

export function distillReconSession(workspace: string, session: string): Promise<ReconSession> {
    return request<ReconSession>(`${reconBase(workspace)}/sessions/${session}/distillations`, 'POST', '{}');
}

export function bindReconDirection(
    workspace: string,
    session: string,
    input: ReconBindingInput,
): Promise<ReconBinding> {
    return request<ReconBinding>(
        `${reconBase(workspace)}/sessions/${session}/bindings`,
        'POST',
        JSON.stringify(input),
    );
}

export function getReconBinding(workspace: string, session: string): Promise<ReconBinding> {
    return request<ReconBinding>(`${reconBase(workspace)}/sessions/${session}/bindings`);
}
