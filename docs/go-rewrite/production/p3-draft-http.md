# P3 local draft HTTP contract

These endpoints are on the local research web router at
`/api/v1/research/workspaces/{workspace}/drafts`. They use the existing local
launch session, Host/Origin boundary and CSRF protection. Writes require
`Content-Type: application/json` and the session's CSRF token. Draft writes and
confirmations also require `Idempotency-Key` (1–200 bytes). Responses carry
`Cache-Control: no-store`.
The outer request must be one JSON object with only the documented field
names; duplicate or unknown envelope fields are rejected with 400.

| Method | Path | Result |
| --- | --- | --- |
| GET | collection | `200 {"items":[draft, ...]}` |
| POST | collection | `201 draft` |
| GET | `/{draft}` | `200 draft` |
| PATCH | `/{draft}` | `200 draft` |
| POST | `/{draft}/previews` | `201 preview` |
| POST | `/{draft}/confirmations` | `201 confirmation receipt` |
| GET | `/api/v1/research/workspaces/{workspace}/reviews/{review}/protocols/1` | `200 protocol and receipt` |

POST example (the partial intent is intentionally not preview-ready):

```json
{
  "template_id": "PRISMA_SLR",
  "template_version": "1",
  "snapshot": {
    "intent": {
      "title": "UAV weed segmentation",
      "research_questions": [
        {"row_id": "q-missing-bands", "text": "How do missing bands affect accuracy?"}
      ],
      "inclusion_criteria": [
        {"criterion": "Reports an accuracy metric", "maps_to_rqs": ["q-missing-bands"]}
      ]
    },
    "field_origins": {
      "title": "researcher",
      "research_questions": "researcher",
      "inclusion_criteria": "researcher"
    }
  }
}
```

`snapshot.intent` is a partial native inception intent; unknown or duplicate
fields are rejected. `field_origins` is an object mapping nonempty field paths
to `researcher` or `template`. Each question requires a stable unique `row_id`;
criterion `maps_to_rqs` entries reference these IDs, not positional `RQ1`
labels. Unknown references are rejected. Preserve IDs when reordering.
Both objects are required, but can be empty. An absent intent field remains
unset; in particular, omit `language_scope` to inherit the template rather than
sending `null`. Do not populate server-assigned protocol identity or timestamp.
Native editable snapshots reject the legacy `languages` field; use
`language_scope` for an explicit restriction or omit it for template inheritance.
An explicitly supplied `language_scope` is attributed to the researcher in the
preview regardless of its stored `field_origins` entry. An omitted scope is
attributed to the pinned template default.

PATCH takes the same full editable snapshot plus `expected_revision`, a
positive integer. This is replacement, not a merge: omitted snapshot fields
remain unset. Incomplete snapshots may be saved; saving is not protocol
readiness or approval. The draft representation is
`{"id":...,"revision":...,"template_id":...,"template_version":...,"snapshot":{...},"digest":...,"state":...}`.
The digest identifies the stored snapshot bytes, not an approved protocol.
For confirmed drafts, collection and individual GET responses may also include
`review_id`, identifying the review whose version 1 protocol can be reopened at
the review protocol endpoint above. Draft write responses and their replayed
receipts retain the representation above without `review_id`.

An idempotency key is scoped to the actor, workspace and operation. Retrying
the same write returns its original response, including for existing v2
receipts. Snapshot comparison ignores object member order, insignificant JSON
whitespace and equivalent string escaping; field presence, values and array
order matter. Duplicate snapshot keys are invalid, not equivalent. Template
identity, and for PATCH the draft ID and expected revision, also matter.
New POST receipts also distinguish an omitted `expected_revision` from null
and from each supplied integer, even though this field does not affect creation.
Historical v2 create receipts did not record this field, so retries of those
receipts cannot distinguish its presence or value. PATCH requires a positive
revision. The original snapshot
bytes and their digest remain unchanged by a replay.
Reusing a key for a different request returns `409 IDEMPOTENCY_KEY_REUSED`. A stale PATCH returns
`409` with `detail.code` = `STALE_DRAFT`, `detail.current_revision`, and
`detail.reload_path`; no update is made. Reload and compare before issuing a
new save with a new key.

## Preview and confirmation

Preview the exact saved revision with:

```json
{"expected_revision": 7}
```

A successful preview contains `preview_id`, `draft_revision`, pinned template
and compiler versions, `encoding_profile`, `fingerprint`, `effective`,
`search_plan`, `question_references`, `status`, `warnings`,
`required_acknowledgments`, and `expires_at`. `canonical_bytes` is a base64
string containing the exact canonical protocol bytes; the fingerprint is
`sha256:` followed by their lowercase SHA-256 hex digest. It is private staging,
not an approved protocol. Preview creation is not idempotent: retrying it can
create a new preview with a different server-generated identity. A preview
expires after 30 minutes, and saving another draft revision makes it stale.
No `Idempotency-Key` is required for preview creation.

Illustrative `201` preview response (placeholder fingerprint and base64 bytes
are not a valid matching pair):

```json
{
  "preview_id": "PRV-example",
  "draft_revision": 7,
  "template_id": "PRISMA_SLR",
  "template_version": "1",
  "compiler_version": "native-v1",
  "encoding_profile": "nexus-native-protocol-v1",
  "fingerprint": "sha256:<64 lowercase hex characters>",
  "canonical_bytes": "<base64 canonical protocol bytes>",
  "effective": [{"path": "/search_strategy/language_scope", "value": {"mode": "unrestricted"}, "origin": "researcher", "label": "No language restriction"}],
  "search_plan": {"concepts": [], "query_summary": "<rendered search plan>"},
  "question_references": [{"source_row_id": "q-missing-bands", "canonical_id": "RQ1"}],
  "status": "Planned, not run",
  "warnings": [],
  "required_acknowledgments": ["IMMUTABLE_PROTOCOL_V1"],
  "expires_at": "2026-12-09T16:45:00Z"
}
```

After reviewing the preview, explicitly confirm with a fresh idempotency key:

```json
{
  "preview_id": "PRV-example",
  "fingerprint": "sha256:<preview fingerprint>",
  "acknowledgments": ["IMMUTABLE_PROTOCOL_V1"]
}
```

Send exactly the required acknowledgment codes (unique and nonempty), including
an empty array if a future preview requires none. The current native preview
requires `IMMUTABLE_PROTOCOL_V1`. Confirmation returns the receipt with
`review_id`, `protocol_version`, `fingerprint`, `receipt_id`, `event_id`,
draft revision and digest, preview ID, actor ID and acknowledgments. An
identical retry with the same key returns the original receipt; changed input
with the same key returns `409 IDEMPOTENCY_KEY_REUSED`. Confirmation closes
the draft and creates one immutable protocol and its bound audit event.

Illustrative `201` confirmation response:

```json
{
  "workspace_id": "WSP-example",
  "receipt_id": "RCT-example",
  "review_id": "REV-example",
  "protocol_version": 1,
  "encoding_profile": "nexus-native-protocol-v1",
  "fingerprint": "sha256:<64 lowercase hex characters>",
  "draft_id": "DRF-example",
  "draft_revision": 7,
  "draft_digest": "<64 lowercase hex characters>",
  "preview_id": "PRV-example",
  "actor_id": "local-actor",
  "acknowledgments": ["IMMUTABLE_PROTOCOL_V1"],
  "event_id": "EVT-example"
}
```

Read `/api/v1/research/workspaces/{workspace}/reviews/{review}/protocols/1`
to receive `receipt`, base64 `canonical_bytes`, and `status`. The byte sequence
and fingerprint match the confirmed preview. The status is **Planned, not
run**: approval does not execute a search or create execution evidence.

Illustrative `200` read-back response (the receipt fields match confirmation):

```json
{
  "receipt": {
    "workspace_id": "WSP-example",
    "receipt_id": "RCT-example",
    "review_id": "REV-example",
    "protocol_version": 1,
    "encoding_profile": "nexus-native-protocol-v1",
    "fingerprint": "sha256:<64 lowercase hex characters>",
    "draft_id": "DRF-example",
    "draft_revision": 7,
    "draft_digest": "<64 lowercase hex characters>",
    "preview_id": "PRV-example",
    "actor_id": "local-actor",
    "acknowledgments": ["IMMUTABLE_PROTOCOL_V1"],
    "event_id": "EVT-example"
  },
  "canonical_bytes": "<base64 canonical protocol bytes>",
  "fingerprint": "sha256:<64 lowercase hex characters>",
  "encoding_profile": "nexus-native-protocol-v1",
  "status": "Planned, not run"
}
```

Preview and confirmation reject malformed, duplicate, unknown or incorrectly
typed envelope fields with 400. Missing required values return 422; readiness
failures return `422 INVALID_PROTOCOL` with a field path. A stale preview or
confirmation returns `409 STALE_DRAFT` with the current revision and reload
path. Expiry returns `409 EXPIRED_PREVIEW`, a fingerprint or acknowledgment
mismatch returns `409 PREVIEW_MISMATCH`, and a second independent confirmation
returns `409 ALREADY_CONFIRMED`. Inaccessible drafts, previews and reviews return
404 without disclosing their existence.

Example errors:

```json
{"detail":{"code":"STALE_DRAFT","message":"Reload and compare the current draft.","current_revision":8,"reload_path":"/api/v1/research/workspaces/WS-example/drafts/DRF-example"}}
```

```json
{"detail":{"code":"EXPIRED_PREVIEW","field":"","message":"Create a new preview."}}
```

An incomplete draft can fail readiness, for example:

```json
{"detail":{"code":"INVALID_PROTOCOL","field":"project_slug","message":"is required"}}
```

```json
{"detail":{"code":"IDEMPOTENCY_KEY_REUSED","field":"","message":"The operation conflicts with an existing request."}}
```

Missing sessions return 401, inaccessible workspace/draft IDs return 404,
malformed JSON 400, non-JSON writes 415, invalid envelope 422, and unavailable
storage 503. Errors have a `detail` object with a machine-readable `code`;
validation failures are not audit events. These endpoints do not provide search
execution evidence.
