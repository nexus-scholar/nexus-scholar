# 08 · Accounts, devices, web and synchronization

**Status:** target design, not a description of the current demo. Existing Go has local fixture sign-in and workspace memberships in `nexus/auth_workspace.go`, workspace-scoped import/read routes in `nexus/web.go` and `nexus/project_import.go`; `verify-local.ps1` exercises two fixture accounts. The separate [sync lab](../../evidence/synthetic-sync-lab-verification.md) proved synthetic signed publication receipts and concurrent **notes** changes, not live methods/screening sync. Python's local console tokens and workspace-scoped API are reference behaviors, not a hosted account system (see [adapter report](06-agent-cli-mcp-console-ui.md)).

## Deployment boundaries

```mermaid
flowchart LR
  UI["React UI / CLI / MCP"] --> Local["Local Go command/query engine"]
  Local --> DB["Per-workspace SQLite + object store"]
  Local --> Out["Transactional outbox + applied receipts"]
  Out <-->|"Authorized commands / events; no DB files"| Relay["Laravel Go web relay + accounts"]
  Relay --> Auth["Account, workspace membership, device and revocation registry"]
  Relay --> Read["Web projections + authorized objects"]
  Browser["Signed-in web browser"] --> Relay
  Worker["Optional provider/compute adapters"] --> Local
```

Local-only reviews require **no web account** and continue offline. Link an account/device only by explicit user action. Use stable workspace, user and device IDs, with mapped legacy IDs, not email or a folder name as authority. Bind sessions/tokens to actor, workspace membership, device and allowed action. Revalidate each server read/write and import. Store provider credentials and refresh tokens in OS/app secret storage or server secret management, never in review exports or synced notes. Synthetic seeded users are not a release-grade authentication system. Host on separate app identity/origin; CSRF for browser mutations, secure cookies and browser reauthentication where warranted; enforce expiring, revocable, scoped credentials for devices. Don't depend on any ID-provider integration to work locally.

**Database placement:** device SQLite is required. For a private single-node web pilot, a separate server-side SQLite store can be evaluated (single writer, local disk, backup). For multi-replica production, plan a separately evaluated SQL server backing the same protocol. Never use shared SQLite, raw WAL replication or file sync to combine user databases.

## Authority and conflict matrix

| Domain | Who can edit / commit | Merge policy |
| --- | --- | --- |
| Private review / protocol Genesis | Local Go engine owns new reviews; only explicitly reviewed local commands finalize. | Workspace and first protocol are atomic. Immutable protocol versions; no silent overwrites. |
| Linked review notes and editable metadata | Assigned author/member, online or offline as allowed. | Revision precondition; retain both sides of conflicting free text, surface resolution, merge only declared disjoint fields. |
| Protocol changes, corpus acceptance, generation/publication heads | Authorized maintainer sends proposal/command. The designated authority validates and commits. The relay must not set a head independently. | Compare base generation/fingerprint, reject stale inputs, manual confirm; no last-writer-wins. |
| Individual screening decisions | Designated reviewer scoped to versioned assignment; web/offline submit as commands. | Append sealed ballot/change with provenance. Reveals are a policy-controlled projection. Conflicting reviewers go to adjudication rather than merging answers. Keep originals. |
| AI ranking/drafts | Private to requesting reviewer by default. | Keep separate from shared scientific decisions; never vote, reveal or adjudicate on behalf of another user. |
| Accounts, invitations and workspace roles | Web identity service authoritative when linked; local workspace remains usable offline for previously authorized local operations. | Revalidate online before shared application. Revoked credentials cannot submit new shared mutations. A device that stays offline cannot be guaranteed to forget bytes it already has; document and test the limit. |
| PDFs and raw provider objects | Sync only when explicitly permitted and needed; workspace ACL and transfer policy apply. | Immutable by hash, verify bytes; send references by default where licensed content may not be shared. |

## Proposed wire flow

Use a versioned envelope containing workspace ID, command ID, actor/device identity, operation type, base revision/fingerprint, payload hash and validation/authorization context. Do not trust ownership roles in the body. Offline commands live in a transactional outbox. Push authenticates the caller and applies idempotently using workspace+command ID; same ID with changed bytes is refused, not overwritten. A per-workspace authority sequence, previous digest or predecessor, and typed events give pull/checkpoint semantics. Mark sent only after a durable receipt; retry/network loss cannot duplicate application. Apply and move the cursor atomically; gaps require replay, not cursor jumps. Double-check revoked membership, expired approvals and cross-workspace IDs at commit time.

For linked workspaces, begin with one designated Go authority and a **read-only web projection** of explicit published snapshots. Then accept low-risk notes commands in both directions. The next gate is durable authorized command intake from collaborators into the workspace authority with offline conflict handling and reviewer blinding. If collaborators must commit while the authority device is offline, design an explicit authority transfer/lease with fencing and recovery as a separate decision; do not implement implicit multi-primary under the name of sync.

Web shares account, authorization, sync receipt/projection, and optionally blobs. Core research rules remain in the same Go module used offline, exposed via narrow commands and queries. On workspace unlink/removal, revoke access and connection tokens; handle tombstones, delivery retry and retention deliberately. Backup and restore relay state, not just the local DB.

**Acceptance:** offline creation with no credentials; link-and-unlink; two users on different machines; scoped lists and downloads; replay, changed replay, stale edit and conflict display; same corpus with independent blind decisions; denied forged role, wrong workspace and revoked device; lagging or restarted device resuming from last receipt; verified signed publication, gap/predecessor handling; no real deployment until private pilot and recovery checks. Test actors and datasets only.
