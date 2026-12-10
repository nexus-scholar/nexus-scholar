# P4 workspace backup and restore

This boundary moves one workspace between installations without a hosted account.
It uses the local launch session and the same loopback Host/Origin and CSRF rules as
the rest of the native research API. The server derives the actor from the session;
it never accepts an actor from request content.

A workspace backup is not the event-log export. The export contains the audit
chain only. A workspace backup is a self-contained restorable copy and therefore
contains private research data.

## Download

`POST /api/v1/research/workspaces/{workspace}/backups` requires an authenticated
local session, the usual Origin/CSRF headers and an active, verified workspace the
actor may access. The response is `application/zip` with
`Content-Disposition: attachment` and `Cache-Control: no-store`.

The snapshot is taken with `VACUUM INTO` from a read-only connection to the live
workspace database. `VACUUM INTO` copies one committed SQLite state, so a backup
taken during an in-progress draft save cannot contain a partial revision. The
snapshot file must pass `PRAGMA integrity_check`, the workspace schema-version
range, full `VerifyAuditSnapshot` (event chain, Genesis protocol and draft
bindings, approval receipts), and catalog operation/identity checks before it is
packaged. A failed snapshot returns 409 `WORKSPACE_UNVERIFIED`; storage failures
return 503.

Generated packages are bounded:

| Bound | Bytes |
| --- | --- |
| SQLite snapshot | 64 MiB |
| Generated package | 96 MiB |
| Uploaded restore package | 96 MiB |
| Manifest | 1 MiB |

Exceeding a bound fails the operation; no partial archive is returned. The
workspace directory and package contain only workspace data. The device catalog,
local sessions, launcher secrets and credentials are excluded. The manifest lists
these exclusions, and the UI states that the package contains private research
data.

## Package format

Version 1 is a ZIP archive with exactly two entries: `manifest.json` and
`workspace.sqlite`. Directory entries, nested or absolute names, traversal names,
duplicate entries, encrypted entries, unknown entries and missing entries are
rejected.

`workspace.sqlite` is the verified `VACUUM INTO` snapshot. It contains the exact
stored protocol bytes, draft revisions, confirmation receipts and audit events.
It does not contain the device catalog or local installation identity.

`manifest.json` is canonical JSON:

```json
{
  "format": "nexus-workspace-backup",
  "format_version": 1,
  "workspace_id": "WSP-0123456789abcdef0123456789abcdef",
  "workspace_name": "Example review",
  "created_at": "2026-12-10T10:20:30.123456789Z",
  "created_by_actor": "ACT-0123456789abcdef0123456789abcdef",
  "creation_operation_id": "OP-0123456789abcdef0123456789abcdef",
  "schema_version": 3,
  "audit_tail_sequence": 42,
  "audit_tail_hash": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "files": [
    {
      "path": "workspace.sqlite",
      "size": 65536,
      "sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  ],
  "excludes": [
    "device catalog",
    "local sessions and launcher secrets",
    "credentials"
  ]
}
```

IDs and hashes above are illustrative. The manifest digest is the SHA-256 of the
exact `manifest.json` bytes. It is shown during inspection and must be repeated in
the confirmation request.

## Inspect and confirm

`POST /api/v1/research/workspace-restores` accepts one multipart file field named
`package`. The upload is streamed into a fresh managed `restore-<random>` directory
inside `NEXUS_DATA_ROOT`, never into an arbitrary user path. Staging validates, in
order: upload size; ZIP structure and names; manifest fields and version; the
expected two-file set; extracted sizes; the SQLite file size and SHA-256 against the
manifest; SQLite integrity; workspace ID, name, owner and creation operation;
schema version and audit tail against the manifest; and full `VerifyAuditSnapshot`.
Checksums alone are not accepted: changing a protocol or draft and recomputing the
file hash still fails the Genesis/receipt bindings.

The 201 response describes the staged package without publishing it:

```json
{
  "restore_id": "OP-0123456789abcdef0123456789abcdef",
  "workspace_id": "WSP-0123456789abcdef0123456789abcdef",
  "workspace_name": "Example review",
  "snapshot_at": "2026-12-10T10:20:30.123456789Z",
  "schema_version": 3,
  "created_by_actor": "ACT-0123456789abcdef0123456789abcdef",
  "previous_owner": "ACT-0123456789abcdef0123456789abcdef",
  "manifest_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "package_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "snapshot_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "audit_tail_sequence": 42,
  "audit_tail_hash": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "recovery": false,
  "receiving_actor": "ACT-fedcba9876543210fedcba9876543210",
  "requires": "RESTORE_AND_TAKE_OWNERSHIP",
  "access_granted_label": "Local ownership: ACT-fedcba9876543210fedcba9876543210"
}
```

`GET /api/v1/research/workspace-restores/{restore}` returns the durable state of
the same operation for this actor. A staged operation is visible only to the actor
that uploaded it; another actor receives 404.

`POST /api/v1/research/workspace-restores/{restore}/confirmations` takes only:

```json
{
  "manifest_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "acknowledgment": "RESTORE_AND_TAKE_OWNERSHIP"
}
```

The digest must equal the inspected package. Unknown, duplicate or missing fields
are rejected with 400. A wrong digest returns 409 `RESTORE_MISMATCH`; a missing or
different acknowledgment returns 422 `RESTORE_ACKNOWLEDGMENT_REQUIRED`. The server
never infers consent from possession of the file.

Refusals:

| Condition | HTTP | Code |
| --- | --- | --- |
| Unsafe/incomplete/corrupt/checksum or binding failure | 422 | `INVALID_PACKAGE` |
| Unknown package format version | 422 | `UNSUPPORTED_PACKAGE` |
| Same active workspace already exists | 409 | `WORKSPACE_ALREADY_ACTIVE` |
| Another restore for this workspace is in progress | 409 | `RESTORE_IN_PROGRESS` |
| Unknown operation for this actor | 404 | `RESTORE_NOT_FOUND` |
| Confirmation digest mismatch | 409 | `RESTORE_MISMATCH` |
| Confirmation against a terminal/unsupported state | 409 | `RESTORE_NOT_CONFIRMED` |
| Upload exceeds 96 MiB or has the wrong form shape | 413/400 | upload error |

A failed stage removes its staging directory and records no catalog entry or
ownership grant. A failed confirmation leaves the durable staged/granting record
for restart reconciliation only; it does not publish a catalog entry.

## Ownership grant

Confirmation is one durable sequence:

1. `staged` → `granting`: record a pending catalog operation (or bind the matching
   unavailable entry) and persist the staged directory.
2. Verify the staged workspace again from disk.
3. In one workspace transaction, set `workspace_metadata.owner` to the receiving
   actor and append exactly one `ownership_recovered` event. The event carries
   `prior_owner`, `recipient_actor`, `manifest_digest` and
   `restore_operation_id`, with the restore operation as the event's operation ID.
   Its ID is derived deterministically from the restore operation ID, making the
   grant idempotent. The full audit snapshot is verified in the same transaction.
4. `granting` → `granted`, recording the recovery event ID.
5. Re-open and verify the staged copy, including expected owner and exactly one
   recovery event.
6. Only then publish: `granted` → `published` in the catalog transaction, point
   the catalog at the staged directory, and store the original response receipt.

Historical creation and approval actors, creation receipts, event bytes, protocol
bytes and fingerprints are never rewritten. The workspace metadata owner and the
catalog authorization are updated for the receiving installation; the creation
receipt's `actor_id`, the Genesis event's actor, and all historical events remain
the original installation's identity.

Replaying confirmation for a `published` operation returns the stored response and
leaves the same one ownership grant and one recovery event. A new upload for an
active workspace is refused. For a matching catalog entry in the **Unavailable**
state (same workspace ID, actor, creation operation and failing verification), the
flow marks `recovery: true`, leaves the damaged directory in place, and repoints
the catalog only after the staged copy verifies. The default path for that entry is
its workspace ID unless an earlier recovery already repointed it.

At startup `Store.Open` reconciles `granting` and `granted` operations before the
ordinary pending-workspace reconciliation: it verifies/creates the ownership grant,
records the event ID, verifies the staged copy, and publishes. An interrupted
operation is therefore resumed on the next launch; ordinary catalog listing hides
workspaces tied to unpublished restore operations.

## Recovery procedure

1. On the source installation, select the workspace, verify its audit, and use
   **Download workspace backup**. Store the `.zip` outside the application data
   root.
2. On the receiving installation with a fresh or empty `NEXUS_DATA_ROOT`, open
   Research. Before creating a workspace, use **Restore from backup**.
3. Choose the package and inspect it. Confirm that the displayed workspace ID,
   snapshot date, historical owner, audit tail and the access to be granted are
   expected.
4. Select **Restore and take local ownership**. Wait for **Restored and
   verified**. The restored workspace opens directly; it is an independent copy,
   and later edits do not alter the source.
5. Verify the workspace audit if desired. The history should show exactly one
   `workspace · ownership_recovered` event for this restore and all historical
   events intact.
6. If the receiving profile already has a damaged catalog entry for the same
   workspace, inspection marks the restore as recovery. The damaged directory is
   preserved and the catalog is repointed to the verified copy.

## Limitations

- Possession of the package plus local-session confirmation authorizes the grant.
  The package is not encrypted and does not prove the operator was the original
  owner. Protect it as private research data.
- There is no hosted identity, sync, merge or divergence reconciliation. A
  restored copy and its source evolve independently.
- The manifest covers only `workspace.sqlite` at version 1. There are no external
  workspace files to list; future referenced objects must extend the manifest file
  list before the format version changes.
- A clean offline profile cannot detect a copy that is still active on another
  installation. It only refuses a duplicate active ID in its own catalog.
- Restore interruption is resumed at launch. There is no interactive resume button
  and no automatic cleanup of abandoned staged directories in this slice.
