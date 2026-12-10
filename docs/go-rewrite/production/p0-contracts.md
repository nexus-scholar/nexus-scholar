# P0 approval and recovery contracts

Freeze these decisions and executable fixtures before committing the first production API. The currently shipped preview handler and its four Python compatibility goldens stay on their existing format. The contracts below are proposed, with no runtime changes in this document.

## 1. Search intent and exact approval

| Draft language state | Effective native protocol |
| --- | --- |
| Unset | Resolve the pinned template. Show the resulting scope and label it as a template default. Fail readiness if the pinned template does not define one. |
| Explicitly unrestricted | `{"mode":"unrestricted"}` with no language list. |
| Restricted | `{"mode":"restricted","languages":["en","fr"]}` with a nonempty, normalized, duplicate-free list in deterministic order. |

Unset means the field is absent in the draft representation. An explicit empty list, conflicting mode/list pair or unknown mode fails validation. Treat language codes according to the P0 validated vocabulary and normalization rules. Preview labels unrestricted as **No language restriction**. An unset draft that inherits English-only must show **English only · Template default** before approval.

Use a separately versioned native encoding profile `nexus-native-protocol-v1`. In its canonical `search_strategy`, replace the legacy `languages` array with the resolved `language_scope` object at the same position in the field order. Order its fields `mode` then `languages`, with the second field present only for restricted scope. Preserve the existing canonical encoding rules for shared fields unless covered by a separate approved change. Persist the profile identifier with the snapshot and receipt. SHA-256 covers the exact stored canonical bytes. Add native golden bytes and hashes for each language mode and prove the existing profile's goldens still pass. Never convert unrestricted into an omitted legacy array.

First release approves the **structured search plan**: ordered concepts, synonyms and operators alongside the applicable search constraints. Text shown as a query summary is a deterministic rendering of those values. It is not an exact database-specific query field. AI proposes typed term or operator edits. It cannot submit opaque query text that the compiler silently ignores. Store actual database/platform query text only in later execution evidence. Keep the canonical plan separate from the read-model status, which remains **Planned, not run** until a formal execution record exists. Explore evidence does not affect search or screening counts.

## 2. Stable draft references and locks

Allocate opaque row IDs for questions and other editable collections independently of order. Use question row IDs in criteria links, and scope locks and proposal targets to field and stable row ID. In preview derive a bijection from question row IDs to `RQ1…RQn` using the exact revision's question order. Translate every criterion target before invoking the canonical encoder. Reject duplicate IDs, links to deleted questions and unknown IDs. Deleting a referenced question requires the same edit to remove or reassign all affected links. Return projected canonical IDs and the source row IDs to the UI for a traceable preview.

A lock protects the value and its recorded origin against model-driven edits. A direct researcher unlock or edit is explicit and revisioned. Neither acceptance with edit, replacement of a parent object, deletion nor reordering via AI may bypass a lock. Recheck applicability in the write transaction against the current revision. Preserve the lock and original provenance on rejection.

## 3. Clean-profile restore and ownership

For this local-only release, possession of a valid native backup plus an explicit **Restore and take local ownership** confirmation from the receiving installation's local session authorizes the grant. Checksums are integrity checks. They do not prove the operator was the original owner. Show the workspace ID, snapshot date and the access that will be granted. Existing historical actor records and event bytes remain intact. In the staged database, append one recovery event recording the recipient local actor, prior owner reference, snapshot manifest digest and restore operation ID. The grant makes this installation's actor the active owner of the restored copy. Historical author IDs remain readable. Hosted/account ownership is outside this recovery rule.

Restore under a pending catalog operation. Validate the package, workspace identity, event chain and Genesis bindings before granting access or publishing. If a matching catalog entry is **Unavailable**, verify the backup ID matches the entry, keep any damaged directory intact, and repoint that entry to the verified staged copy after it is ready. Refuse to register a second active copy in the same profile or overwrite an available workspace. A clean offline profile cannot discover a copy still active elsewhere. Make clear that the restored copy is independent and subsequent edits will diverge. On interruption reconcile using the restore operation ID and its staged receipt. Replays leave one ownership grant. Test a fresh profile, authorized edit, unavailable-entry recovery, no overwrite, restart and retry.

## 4. What audit verification attests to

The hashed Genesis event binds workspace and review IDs, protocol version and encoding profile, approved fingerprint, exact draft revision and digest, preview/receipt IDs, approving actor ID and sorted unique acknowledgment codes. The receipt and protocol row refer to the same event and values. Verify from one consistent snapshot: check chain order and event hashes, recompute SHA-256 over the saved protocol bytes and the recorded draft revision bytes, and compare all bindings and references. A chain with an altered protocol blob or mismatched approval receipt must fail. Display **Verified** only for the stated check scope, with the verified tail sequence and checkpoint status.

An offline verification bundle includes the referenced canonical protocol and draft bytes plus the receipts for the exported Genesis events. If the bundle contains only the event log, label the result **Event chain checked**. Draft evidence exports may contain private research data and must be explicit. Without an independent checkpoint, these checks cannot attest to original authorship or detect replacement of the entire chain with a consistent one.

## 5. Proposal disposition

Model output is typed data. Reject a malformed envelope. Within a valid envelope, validate operations individually so one invalid operation does not erase an independent valid term suggestion. A claim that the search is complete is invalid and cannot create either a proposal to apply or an execution record. Keep only a bounded validation issue for it. An English-only change against the locked unrestricted choice is ineligible and shown as blocked. It must remain impossible to apply even if resubmitted directly to the API.

One decision command records each selected material operation individually, can group eligible low-impact changes, and can explicitly dismiss the other undecided proposals in the same run. Record blocked proposals as blocked, with a dismissal if requested. Apply allowed choices, decisions and any resulting draft revision atomically with audit and receipt. A result from an outdated revision is stale and cannot be applied. Manual preview may proceed while a run is outstanding, failed or abandoned because it compiles only the durable draft revision. Applying a proposal after preview changes the revision and invalidates the preview. On confirmation the draft closes, queued work is cancelled and late results cannot become actionable. Cancellation, invalid output and dismissal never add search execution evidence.
