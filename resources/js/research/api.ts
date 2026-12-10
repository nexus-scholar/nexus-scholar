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
export type Problem = { code?: string; field?: string; message?: string; current_revision?: number };
export type View = 'draft' | 'protocol' | 'audit';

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
