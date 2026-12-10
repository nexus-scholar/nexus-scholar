# Core services, data and API

## Service boundaries

Build on the existing Laravel Go shell and pure Go compiler. Handlers translate HTTP requests into typed application commands. The service derives the actor and rechecks scope, state and policy inside the write path. React owns presentation and editable form state. SQLite owns committed state. The model never receives application credentials, write tools or authority to run commands.

| Area | Owns |
| --- | --- |
| Workspace | Local catalog, workspace metadata, access policy, native backups and recovery |
| Inception | Drafts and revisions, template pins, proposals and decisions, readiness, preview and confirmation |
| Protocol | Typed protocol projection, versioned canonical encoding, immutable version 1 |
| Audit | Append, chronologically read, verify and export committed domain events |
| Settings | Workspace AI policy and the configured local model for the assisted increment |

Use the per-workspace SQLite design in [storage](../modules/07-sqlite-storage-migration.md). The device database owns the workspace catalog and local actor identity. The workspace database owns reviews and their transactional history. Use an installation-local actor bound to a session issued by the desktop launcher on loopback. No demo credentials in the production entry point. Keep device preferences separate from scientific configuration. A future hosted identity can link to the local actor without rewriting historical events.

The loopback server validates Host and Origin, uses an expiring one-time launch exchange for an HttpOnly SameSite session, and protects browser writes with CSRF checks. Keep credentials and handshake material out of URLs after launch and out of logs. Resolve workspace IDs through the authorized catalog for every request. The local workspace owner can manage the workspace, settings, drafts and confirmations. An internal worker can claim its assigned job and append its typed run outcome only. A provider is an external source of proposed data and never an actor with workspace permissions. An offline verifier reads a supplied snapshot without modifying it.

## Workspace lifecycle

- Create a fresh stable workspace ID. Its display name is never interpreted as a filesystem path. The catalog maps the ID to a managed local directory. Duplicate display names are allowed and disambiguated in the UI.
- Provisioning spans two stores. Record a catalog operation and pending entry under one stable operation ID, initialize the workspace database and append its creation event, then publish the entry as active. Repeat and reconcile startup using those identifiers. An interrupted operation remains pending or unavailable until its identity and creation receipt can be verified. Never silently drop a directory or attach one based only on its name.
- A missing database is **Unavailable**, with retry and backup recovery options. Workspace rename, archive and permanent delete are outside the manual launch slice.
- Back up using a consistent SQLite snapshot with a manifest of IDs, schema versions, checksums and referenced objects. Exclude device credentials. Restore into staging, verify the package, and require explicit local ownership recovery. Keep historical actor IDs. Recover a matching unavailable entry without overwriting its old files. See [P0 restore rules](p0-contracts.md#3-clean-profile-restore-and-ownership).

## Logical SQLite schema

Names below are proposed contract names. Scope every object lookup to its workspace and enforce same-scope foreign keys where tables share a database. Run migrations transactionally where supported. Enable foreign keys on every connection. Serialize writes per workspace, bound retry for lock contention, and test the chosen SQLite journal and durability modes on Windows.

| Relation | Key and invariants |
| --- | --- |
| Device `workspace_catalog` | `workspace_id`, managed relative path, provision state, last opened timestamp, operation ID. Paths stay under the managed root. |
| Workspace `workspace_metadata`, `actors`, `workspace_settings` | One workspace row with revision, status and display metadata. Local principal is the initial owner. Settings carry their own monotonic revision. |
| `drafts`, `draft_revisions` | Draft ID and current revision. Revisions are immutable and unique by draft and revision number. Store structured intent, template ID/version, field origins and revision digest. Stable row IDs survive reordering. Confirmed drafts retain a receipt reference and are read-only. |
| `ai_runs`, `proposals`, `proposal_decisions` | Unique run ID, input snapshot digest and bounded job state. Proposal belongs to a run. Decisions record actor, proposal and exact output or edited value digest. State is projected from immutable decisions. |
| `previews` | Preview ID, initiating actor, draft revision, template and compiler versions, allocated protocol identity, canonical bytes and digest, acknowledgment set and expiry. A preview is private staging, with no protocol authority. |
| `reviews`, `protocol_versions` | Stable review ID and version 1. Protocol row binds immutable bytes, canonical encoding profile, fingerprint, intent/revision lineage and Genesis event. Unique review/version and a unique Genesis per draft. |
| `audit_events`, `operation_receipts` | Per-workspace sequence and event digest. Unique receipt by actor, operation and idempotency key within the workspace. Binds normalized request digest and response. |

Keep the existing compatibility surface separate. User-facing legacy migration is deferred. Later import must preserve original canonical bytes and encoding identifiers. Unknown formats remain read-only or quarantined.

## Draft, protocol and confirmation

Draft lifecycle for manual launch: **Editable → Confirmed**. Save uses optimistic concurrency against the expected revision. A stale save returns both the current revision identifier and a reload/compare path. UI saves debounced changes and shows Saving, Saved on this device, Conflict or Unsaved. Failed saves retain local edits in the active session.

Protocol preview takes an exact draft revision, resolves template defaults, validates stable references, projects canonical question IDs and compiles in Go. See [P0 search and row rules](p0-contracts.md#1-search-intent-and-exact-approval). The response includes canonical fingerprint, values with provenance, field-linked errors, warnings and required acknowledgments. Persist only successful previews. Use a server-generated protocol ID and timestamp pinned in the preview. The draft remains editable and any edit makes an earlier preview stale. Preview expiry uses a server clock and a default of 30 minutes.

Confirmation is explicit. Under one workspace write transaction, check a matching receipt first after current access checks. For a new command, recheck actor, latest draft revision, preview scope/expiry, compiler and template pins, exact fingerprint, required acknowledgments and uniqueness. Write the review, canonical protocol version 1, confirmed draft state, bound Genesis audit event and receipt atomically. A retry with the original key and identical request returns the original receipt after a lost response. A reused key with another payload fails. Two independent confirms yield one review and one creation event.

The manual release creates and reads immutable version 1. Show this limit before confirmation and let the researcher return to the draft. Amendments and downstream protocol migration require a separate release decision.

## Audit trail

Append a typed event in the same transaction as its domain mutation. Manual launch covers workspace creation, local ownership recovery, draft create and revision, and protocol confirmation. The assisted increment adds proposal decisions, run terminal states and workspace AI policy changes. Draft autosave events capture revision and changed field paths, with sensitive content held in its originating record. Ordinary reads and validation failures belong in bounded diagnostics, outside the authority chain. Never place credentials, raw prompts or unredacted transport errors in events.

Event envelope v1 has workspace ID, sequence, event ID, UTC timestamp, actor ID and kind, object kind/ID, action, correlation and causation IDs where applicable, payload version, typed payload, previous hash and event hash. Use the reviewed Contract v1 encoder and its encoding identifier, SHA-256, and an all-zero 32-byte previous hash at sequence 1. Hash the canonical envelope with `event_hash` omitted. Sequence defines order. Clock values record observed time and may be nonmonotonic. Persist exact hashed bytes and test tampering, gaps and reordering. A locally stored chain detects inconsistency but cannot prove authenticity against a writer who can replace the whole database. An independently stored checkpoint is needed to detect truncation or full-chain replacement.

Audit UI provides a readable chronology with actor/origin and revision links. Add bounded reads and basic offline export. The export manifest records encoding version, first/last sequence and hash, and checkpoint status. [P0 Genesis binding](p0-contracts.md#4-what-audit-verification-attests-to) specifies the bytes and receipt required for full verification. Verify and back up from consistent read snapshots. On integrity failure, show the failed check and open the workspace read-only pending recovery. Detailed filters and background export UI are deferred.

## HTTP contract for the new service

Use the new prefix `/api/v1/research` so the current prototype remains independently testable. JSON commands use `Idempotency-Key` and revision preconditions on updates. Header values do not establish actor identity. Allocate IDs server-side. Return stable machine codes and field paths beside plain-language messages. UI uses request and correlation IDs for support.

| Resource under prefix | Contract |
| --- | --- |
| `GET/POST /workspaces`, `GET /workspaces/{w}` | List, create and open/read. |
| `POST /workspaces/{w}/backups`, `POST /workspace-restores` | Consistent bounded backup and staged recovery at device scope. |
| `GET /templates` | Immutable template IDs, versions and field descriptors including defaults. |
| `GET/POST /workspaces/{w}/drafts`, `GET/PATCH /workspaces/{w}/drafts/{d}` | List/create/read/save. PATCH uses a typed editable draft snapshot with expected revision. Omissions in that snapshot remain unset. |
| `POST /workspaces/{w}/drafts/{d}/previews`, `/confirmations` | Preview exact revision. Confirm with preview ID, digest and acknowledgments. |
| `GET /workspaces/{w}/reviews/{r}/protocols/1` | Read the immutable first protocol and its receipt. |
| `POST /workspaces/{w}/drafts/{d}/ai-runs`, `GET …/ai-runs/{run}`, `POST …/ai-runs/{run}/cancel`, `POST …/proposal-decisions` | Request/poll/cancel work and decide proposals with exact base revision. See [AI design](review-desk-ai.md). |
| `GET /workspaces/{w}/audit`, `POST …/audit/verifications`, `POST …/audit/exports` | Scoped, cursor-based history, verification and offline export. |
| `GET/PATCH /workspaces/{w}/settings`, `POST /settings/provider-tests` | Assisted increment only. Workspace AI policy, visible model and destination, and an explicit bounded connectivity test. |

Response conventions: 201 for committed creation, 202 for queued work, 404 for inaccessible workspace objects, 409 for state/revision/idempotency conflicts, 422 for field or policy validation, 429 for bounded quotas and 503 for unavailable storage/providers. A recoverable conflict returns its specific code such as `STALE_DRAFT`, `EXPIRED_PREVIEW` or `IDEMPOTENCY_KEY_REUSED`. Authentication failures return 401. Role denials within accessible workspaces return 403. Test the compatibility edge against the existing Go API separately.
