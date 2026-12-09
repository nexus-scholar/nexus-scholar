# 07 · SQLite authority, storage, migration and recovery

**Status:** proposed architecture for the independent Go rewrite. The earlier [SQLite migration spec](../../sqlite/nexus-sqlite-migration-spec-final.md) describes a separate Python migration effort. It supplies invariants and fixtures, not the programming-language allocation or a deployed schema.

## Current evidence and boundary

- Python has a file-based workspace catalog and durable-artifact scheme: `src/scholar_harness/workspace/{catalog,manifest,atomic,audit,identity}.py` and `src/scholar_harness/contracts/{acceptance,canonical,chain,identifiers}.py`. Start with `tests/console/test_workspaces_api.py`, `tests/test_contract_artifact_chain.py`, `tests/test_contract_acceptance.py` and `tests/conformance/`.
- The Go starter at 251e0af has a **single app SQLite DB** with sessions, local demo users/workspaces/memberships, RIS audits and native import receipts/bytes (`nexus/storage.go`). Inception is preview-only. Do not migrate these prototype tables in place into the new authoritative model without an explicit reviewed adapter.
- SQLite databases used by the [M1 shadow](../../evidence/sqlite-m1-native-parity.md), [M2 screening prototype](../../evidence/sqlite-m2-screening-parity.md), and [synthetic sync lab](../../evidence/synthetic-sync-lab-verification.md) are different stores. Verified fixtures do not establish that any real workspace can be cut over.

## Proposed store layout

| Store | Proposed data and owner | Never put here |
| --- | --- | --- |
| Local catalog DB | Local profile ID, workspace UUID-to-relative-location mapping, last open, display preferences, linked account and device identifiers, pending link state. Device-local; workspace DB contains authoritative workspace identity. | Provider secrets, scientific decisions, a shared global SQLite file mounted over a network. |
| Per-workspace SQLite DB | Format/version, workspace metadata, named roles/actor references, template and draft revisions, finalized protocols, durable runs/jobs, structured artifacts and projections, decision/approval ledger, publication heads, sync outbox/inbox/receipts/cursors. | Other workspaces, large original PDFs and regenerable indexes. |
| Local content-addressed object store | Large exact source binaries, PDF originals, bulky provider responses where policy permits. Address by SHA-256 with length, media type and retention in a DB manifest. | An untracked document silently backing an authoritative claim. |
| Derived/index store | Optional PDF text/sections and evidence spans may be persisted as versioned artifacts; search/vector/graph caches are rebuildable by recorded input versions. | Sole copy of scientific evidence or final decisions. |

Store small bounded authoritative payloads as raw BLOBs alongside typed/indexed fields. Never hash a database's row layout or a JSON reserialization. Keep the namespaces separate: raw blob SHA, canonical contract fingerprint, run identity, audit envelope version and template version. Never mint a new ID for a migrated object merely because its file path changed. Keep the imported legacy IDs and original bytes or an explicit verified mapping. Use foreign keys (enabled on every connection), uniqueness, CHECK constraints, ordered per-workspace event sequence and schema version checks. Denormalized counters are rebuildable from durable facts.

### Core relations (proposed; not existing SQL)

- `workspaces` → `drafts` → `draft_revisions`; `protocols(workspace_id, version, canonical_blob, fingerprint, intent, template_id, template_version)`. Active protocol pointer references an immutable version.
- `runs` → `operations` → `artifacts`; `artifact_inputs` and `artifact_blobs` preserve exact provenance. `source_imports` → `source_records` → `corpus_membership` → `studies`. Corpus versions freeze the dedup model and result.
- `screening_rounds`, `screening_assignments`, `decisions`, `reveal_events`, `adjudications`, `approvals`, `publications`; proposals/notes are separate from decisions. Publication points to verified generation/artifact references and never consumes a draft by accident.
- `documents`, `extractions`, `evidence_spans`, `claim_evidence`, `verification_results`: bind to corpus, protocol and exact evidence versions. Keep provider/algorithm provenance separate from human acceptance.
- `workspace_events`, `outbox`, `applied_commands`, `sync_conflicts`, `replica_cursors` (see [sync](08-account-web-sync.md)). Local action, its audit event and its sync outbox entry are written in one transaction.

## Writes, backup and failure handling

Only a workspace repository service mutates state; CLI, React, MCP and workers call commands, not SQL. Prefer one serialized write path per workspace with bounded retry for contention. Readers may use snapshots. Use a local disk and evaluate WAL/durability on Windows. SQLite's [WAL documentation](https://sqlite.org/wal.html) explains why WAL DB connections require the same host; never use a shared drive or file sync as the replication protocol. Back up using a consistent [SQLite backup](https://sqlite.org/backup.html) plus object manifest and verified blobs, not a loose copy of the main DB while it is active. Choose durability settings from crash tests, not benchmarks alone.

For large blobs, write to a same-volume temporary path, verify bytes/hash, and atomically publish the immutable file **before** creating its DB reference. A crash can leave an unreferenced blob, not a committed reference to an incomplete file. Collect unreferenced files only after grace period, restore rehearsal and reference walk; never delete unknown legacy files. Document OS-level flush limits and test file locks, disk full and power-loss behavior on Windows. Backup includes schema version, exact authority objects, and delivery receipts; object manifests and restore count/digest checks are required.

### Legacy migration is explicit

1. Import a read-consistent export of a disposable or approved frozen workspace into a **new** Go store. Compare native IDs, artifact DAG, source/study counts, row bytes, and protocol hashes. Reject malformed or out-of-scope data without partial writes.
2. Keep import receipts pinned by manifest digest and source revision; retry reuses receipt. Untrusted bundle is evidence, not an actor authorization. Do not upgrade a legacy protocol or rewrite registration identity as a side effect.
3. A later take-over needs quiesced legacy writers, audit/currentness checks, backup and tested read-only rollback. Keep only one mutable scientific authority for each workspace. Never dual-write Python files and Go DB.
4. The Go app runs without Python for newly created reviews; migration utilities may be separately packaged for legacy customers. Existing prototype account/runtime state is not silently copied.

**Acceptance:** reproduce corpus identity/reference fixtures; scope all queries and composite FKs; fail migration mid-flight and show rollback; verify restart and crash at every critical transaction boundary; restore from clean profile; verify exact hashes and the publication head; verify local Genesis + audit + outbox atomicity without Python or network. Use non-production fixture copies and record error and exit evidence.
