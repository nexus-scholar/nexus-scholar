# P2 audit HTTP boundary

These endpoints use the existing local session, loopback Host and Origin boundary;
the verification POST is also subject to the web router's CSRF protection. The
server derives the actor from the session and resolves the workspace against its
authorized catalog. A missing or inaccessible workspace returns 404 without
revealing which condition occurred. Responses are JSON with `Cache-Control:
no-store`; request headers and parameters never establish actor identity.

## History

`GET /api/v1/research/workspaces/{workspace}/audit` returns events in ascending
sequence order. The optional `after` cursor is the last sequence already seen
(default 0), and `limit` is a page size (default 50, maximum 100). Both are
decimal integers; negative, malformed, repeated or out-of-range values are
rejected with 422 `INVALID_AUDIT_CURSOR`. Unknown query keys are rejected.
The cursor ranges from 0 to 9223372036854775807 inclusive. The next cursor is the last returned sequence when more
events remain; otherwise it is null. Clients must treat cursors as positions,
not proofs that a chain is intact.
Sequences at or below zero are excluded from cursor pages. Every page includes
`nonpositive_sequence_count`, the number of such stored rows observed in the
same read snapshot; a nonzero count signals corruption that pagination cannot
show. This count is not a substitute for verification.

History is an inspection surface, not an implicit verification. In particular,
an integrity failure must not erase the readable chronology or replace it with
an empty successful page. Stored events are untrusted data: display their
content as data, never as executable markup. Each event includes `sequence`,
`event_id`, `encoding`, `event_hash`, `envelope_base64`, `truncated`, and
`envelope` (parsed JSON, or null if corrupt or truncated). Base64 contains the
stored bytes when `truncated` is false; a truncated entry is not a complete
representation of the stored envelope.

For example, a page from an unverified history (the abbreviated envelope is
illustrative, not evidence of a valid event):

```http
GET /api/v1/research/workspaces/WSP-0123456789abcdef0123456789abcdef/audit?after=0&limit=1
```

```json
{
  "events": [{
    "sequence": 1,
    "event_id": "EVT-example",
    "encoding": "contract-v1",
    "event_hash": "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
    "envelope_base64": "e30=",
    "truncated": false,
    "envelope": {}
  }],
  "next_cursor": 1,
  "nonpositive_sequence_count": 0
}
```

Request the next page with `after=1&limit=1`; its `next_cursor` is null if
there are no further events.

## Verification

`POST /api/v1/research/workspaces/{workspace}/audit/verifications` performs a
read-only verification from a consistent snapshot. A failed integrity check
is a normal verification result, not a successful attestation and not a generic
storage failure: both outcomes return 200, with `status` equal to `verified`
or `failed`. The POST takes no parameters; its body is ignored and bounded to
16 KiB by the router. Results include `scope`, `tail_sequence`, `tail_hash`,
`checkpoint_status`, and `failure`. On failure the tail fields are null and
`failure` contains `code`, `sequence`, and `event_id`; on success `failure`
is null. Checkpoint status is `not_available` because no independent checkpoint
is currently consulted. Both outcomes include `checkpoint_limitation`, explaining
that consistent replacement or truncation and authorship cannot be established.
Failure details contain no filesystem paths or raw
database errors. Actual I/O failures remain 503 `STORAGE_UNAVAILABLE`.

Full verification covers the chain and the Genesis protocol bytes, draft
revision bytes, and approval receipt bindings described in
[P0](p0-contracts.md#4-what-audit-verification-attests-to). A chain-only check
must not be labeled full verification. No external checkpoint means that a
consistent full-chain replacement or truncation cannot be ruled out and
original authorship is not proven. Integrity failure must prevent subsequent
authority-changing writes pending recovery, while preserving history access.
The `checks` array names the intended scope: `event_chain`,
`genesis_protocol_and_draft_bindings`, and `approval_receipts`. On a failed
result it does not assert that every listed check completed or passed. This
scope excludes the contents of unrelated unapproved draft revisions.
Draft and confirmation operations that encounter a detected integrity failure
return 409 `INTEGRITY_FAILURE` with recovery guidance and no private failure
details; this is distinct from an unavailable storage 503.

For either example, send a bodyless
`POST /api/v1/research/workspaces/{workspace}/audit/verifications` with the
session and CSRF protection described above. A successful response is HTTP 200:

```json
{
  "status": "verified",
  "scope": "full",
  "tail_sequence": 3,
  "tail_hash": "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
  "checkpoint_status": "not_available",
  "checkpoint_limitation": "Without an independent checkpoint, replacement or truncation of a consistent chain cannot be detected and authorship cannot be established.",
  "checks": ["event_chain", "genesis_protocol_and_draft_bindings", "approval_receipts"],
  "failure": null
}
```

A protocol or draft binding failure is also HTTP 200, but does not attest a
verified tail:

```json
{
  "status": "failed",
  "scope": "full",
  "tail_sequence": null,
  "tail_hash": null,
  "checkpoint_status": "not_available",
  "checkpoint_limitation": "Without an independent checkpoint, replacement or truncation of a consistent chain cannot be detected and authorship cannot be established.",
  "checks": ["event_chain", "genesis_protocol_and_draft_bindings", "approval_receipts"],
  "failure": {"code": "genesis_evidence", "sequence": 3, "event_id": "EVT-example"}
}
```

IDs and hashes in these examples are illustrative.

## Event-log export

`POST /api/v1/research/workspaces/{workspace}/audit/exports` uses the same
session, origin and CSRF protections as verification. The body is ignored and
limited to 16 KiB. It returns a JSON bundle with `manifest` and ordered `events`
from one SQLite read snapshot. The manifest identifies the workspace, encoding
(`contract-v1`), `first_sequence`, `first_hash`, `last_sequence`, `tail_hash`,
`checkpoint_status`, `scope: "event_chain"` and `label: "Event chain checked"`.
Each event carries its sequence, ID, encoding, SHA-256 hash and exact stored
envelope bytes in `envelope_base64`; no event is silently truncated.

This checks the event chain only. It does not verify Genesis protocol or draft
bindings or approval receipts and is not a full offline verification bundle.
No separate protocol bytes, draft bytes or receipt records are exported.
However, exact Genesis event envelopes themselves contain receipt identifiers
and approval details; handle the bundle accordingly. The manifest includes a
`privacy_warning` and a `checkpoint_limitation`: without an independent
checkpoint, consistent replacement or truncation and authorship cannot be
established.

The complete serialized JSON response is limited to 8 MiB and 10,000 events.
If either limit would be exceeded, the server returns 413
`AUDIT_EXPORT_TOO_LARGE`, without a partial export. A damaged or incomplete
chain returns 409 `INTEGRITY_FAILURE`; history remains available for inspection.
Inaccessible workspaces return 404 and storage failures return 503. Workspace
backup and recovery are documented separately in
[P4](p4-backup-restore.md); this export remains an event-chain-only artifact.
