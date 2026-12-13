# Approved-protocol read boundary (frozen at M4)

Status: frozen for corpus/search consumers. This is the exact read shape a
future corpus importer or search executor may depend on. Anything not listed
here is not part of the boundary.

## Endpoint

`GET /api/v1/research/workspaces/{workspace}/reviews/{review}/protocols/1`

- Registered in `handlers/researchworkspaces/protocols.go`
  (`registerProtocols`, `showProtocol`).
- Backed by `Store.GetProtocol`
  (`internal/workspace/protocols.go`) in a read-only transaction that
  re-validates the audit chain, the Genesis event, the confirmation request
  and the stored preview before returning anything. A tampered row reads as
  unavailable, never as a partial protocol.

## Response shape (`workspace.Protocol`)

| Field | Source | Meaning |
| --- | --- | --- |
| `receipt` (`workspace.Confirmation`) | stored confirmation | `workspace_id`, `receipt_id`, `review_id`, `protocol_version` (always `1`), `encoding_profile`, `fingerprint`, `draft_id`, `draft_revision`, `draft_digest`, `preview_id`, `actor_id`, `acknowledgments`, `event_id` |
| `canonical_bytes` | `protocol_versions.protocol` | The exact approved protocol bytes (JSON below). Treat as opaque: parse, never re-serialize for identity. |
| `fingerprint` | `protocol_versions.fingerprint` | `sha256:` + hex SHA-256 of `canonical_bytes`. Stable across reads and restarts (asserted by `TestResearchProtocolHTTPJourney`). |
| `encoding_profile` | receipt | Native encoding profile id. |
| `status` | constant | Always `Planned, not run` (`inception.PlannedStatus`). Approval is not execution. |

## Canonical bytes — fields consumers may read

- `protocol_id`, `project_slug`, `playbook_type`, `created_at`, `$schema`
- `metadata.title`, `metadata.lead_researcher`, `metadata.target_venue_type`, `metadata.timeline_weeks`
- `epistemology.unit_of_analysis`, `epistemology.epistemological_rationale`, paradigm/framework fields
- `research_questions[]` — `{id: "RQ1"…, text, target_facet, synthesis_type, required_evidence_type}` (canonical ids only)
- `search_strategy` — structured search intent:
  - `core_concepts[]` — `{concept, synonyms[], boolean_operator: "AND"|"OR"}`
  - `target_databases[]`, `date_range{start_year, end_year}`
  - `language_scope{mode: "unrestricted"}` or `{mode: "restricted", languages[]}` (native drafts)
  - `open_access_preferred`, `target_candidate_pool_size{min,max}`, `golden_seeds[]`
- `screening_criteria` — `inclusion[]` / `exclusion[]` of
  `{id: "INC-01"/"EXC-01"…, criterion, maps_to_rqs: ["RQ1"…], reason_category}`,
  plus `two_tier_screening`

## What is deliberately NOT in the `GetProtocol` response

- **Effective restrictions with origins** (`effective[]`:
  `{path: "/search_strategy/language_scope", value, origin: "researcher"|"template", label}`)
  and **`question_references[]`** (`{source_row_id → canonical_id: "RQn"}`) exist on the
  **Preview** payload returned by `POST …/drafts/{draft}/previews` at
  confirmation time. They are validated again inside `readProtocol` but are
  not re-exposed by `GetProtocol`. Consequence for consumers: use the
  canonical `RQn` ids and `maps_to_rqs` in the canonical bytes; the
  draft `source_row_id` mapping is a preview-time concern of the inception
  UI, not part of the frozen corpus/search boundary. The effective language
  restriction itself (mode/languages) **is** in `canonical_bytes`; only its
  origin label is preview-only.
- Draft snapshots, assistance runs/proposals, and audit envelopes are not
  part of this read. Provenance per included decision lives in the
  workspace audit/decisions, not in the protocol bytes.

## Invariant: approval creates no search execution

Opening a draft, creating a preview and approving a protocol create **no**
search/execution record of any kind. The current schema has no
search/execution tables at all, and
`TestResearchProtocolHTTPJourney`
(`tests/feature/research_protocol_journey_test.go`) already asserts the
guard that must keep holding when those tables arrive: after confirm +
protocol read-back it counts every `%search%`/`%execution%` table and
requires zero rows, requires the audit log to contain no
search/execution action, and requires exactly one Genesis protocol event.
The same test asserts read-back equality (`canonical_bytes` identical to
the approved preview, fingerprint = SHA-256 of those bytes).
