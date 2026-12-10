# Implementation packets and release gates

Give an implementation agent one packet and its dependencies. Start by freezing the [narrow P0 contracts](p0-contracts.md). Land the workspace creation event with provisioning. Then prove the manual slice through a thin UI before enabling AI. Freeze additional endpoint schemas as their packets begin.

| Packet | Depends on | Agent deliverable | Done when |
| --- | --- | --- | --- |
| P0 · Contracts and fixtures | — | Language states, structured search plan, stable row mapping, ownership recovery, Genesis event/receipt binding, assisted proposal disposition. | Existing four Python/Go compatibility goldens still pass. Native Systematic fixtures pin agreed bytes and refusal cases. |
| P1 + P2 append · Workspace foundation | P0 | Local actor bootstrap, managed workspace IDs, catalog provisioning/reconciliation, SQLite migrations and atomic creation event. | Create and reopen offline. Prove interruption and restart around the catalog and workspace writes. |
| P3 + P5 manual · Inception and protocol | P1 + P2 append | Two or more durable drafts, revision checks, Systematic preview, exact Genesis, review read-back and a thin manual React flow. | Offline journey verifies stale saves, replay, one Genesis and exact stored bytes through the UI. |
| P2 verify + P6 manual · Recovery and release | P3 + P5 manual | Readable chronology, audit verification/export, native backup and staged clean-profile recovery, offline startup and recovery evidence. | Verify the same protocol bytes and a valid approval after restore. Receiving actor can edit. Integrity failures block launch as a writable workspace. |
| P4 + P5 assisted · AI drafting | P3; independent of the manual launch gate | One configured local adapter and a deterministic fake, workspace enablement and scope, typed brief-to-draft proposals and UI review. | Both paths pass the search-provenance fixture. Locked fields, invalid claims, stale results, cancellation and manual continuation are exercised. Enable assistance only after these pass. |

Agents should attach changed file paths, commands and results, migration effects and contract deviations. Keep the existing app for existing reviews. Defer legacy import and amendments. Expose Scoping and Rapid only after their native end-to-end paths test effective restrictions and acknowledgments. Manual launch does not depend on a local model.

## Contract examples to freeze in P0

Successful preview example. The hash here is illustrative. The API uses the full canonical digest and does not accept a client-computed substitute.

```json
{
  "preview_id": "prv_123",
  "draft_revision": 7,
  "template": {"id": "PRISMA_SLR", "version": 1},
  "encoding_profile": "nexus-native-protocol-v1",
  "fingerprint": "sha256:<64 lowercase hex characters>",
  "effective": [
    {"path": "/search_strategy/language_scope", "value": {"mode": "unrestricted"}, "origin": "researcher"}
  ],
  "warnings": [],
  "required_acknowledgments": [],
  "expires_at": "2026-12-09T16:45:00Z"
}
```

Confirm request takes the preview ID and fingerprint above and an array of acknowledged codes. Return review ID, protocol version, fingerprint, audit event reference and operation receipt. A field error includes path, rule code and message. A conflict includes current revision and no authoritative write.

Proposal example for an existing draft. Identification, policy impact and current state are assigned by the application.

```json
{
  "operation": "add_question",
  "value": {
    "text": "How does band misregistration affect weed segmentation accuracy?",
    "target_facet": "sensor robustness",
    "required_evidence_type": "quantitative comparative evaluation"
  },
  "rationale": "Separates band alignment from missing data.",
  "assumptions": ["The review includes comparative evaluations."],
  "evidence_ids": []
}
```

The example is a typed candidate, pending validation against the chosen template and compiler enums. If a user individually accepts several material proposals from one run, send those explicit choices together in one atomic decision command. This avoids invalidating the remaining choices halfway through an acceptance session. No blanket approval substitutes for those choices. If a later decision meets an outdated base revision, require a fresh run.

## P0 fixture: approving a search plan does not run a search

Use synthetic data and stub providers only. A search plan, an exploratory result, and evidence of an executed search are distinct records. Protocol confirmation must not change any of them into another type.

- **Manual baseline:** Create a local Systematic draft with explicit unrestricted language scope and structured search terms. Confirm the preview, reload, and replay the request. Verify the same approved plan, exact bytes, one Genesis event, **Planned, not run** status and no execution event or record.
- **Assisted variant:** Lock the unrestricted choice. Stub the assistant to suggest a structured search term edit, an English-only filter and an unsupported "search complete" operation. Supply preliminary Explore results separately. Reject the completion operation as invalid. Ensure the filter cannot be applied. Select only the term edit and dismiss the remainder. Repeat the manual assertions and check that language value and origin survive, the preview shows the effective term change, and Explore records do not count in search or screening totals.
- **When formal search or import ships:** Import one synthetic as-run record with its exact query, database/platform, date, restrictions, raw count and source artifact. Import a separate legacy export with unknown date and restrictions. Preserve those unknowns and distinguish **Executed, documented** from **Historical, evidence incomplete**. An approved query, AI suggestion, or deduplication must never fill missing execution metadata or add exploratory results to formal totals. Verify the same distinction after reload and export.

Freeze the representations and fixtures in P0. Assert confirmation in P3, visible status in P5 manual, and proposal handling in P4 + P5 assisted. Keep the historical import cases for search-evidence import.

## Acceptance matrix

| Scenario | Evidence of success |
| --- | --- |
| New install offline | Create a workspace, save two distinct drafts, restart, resume one, confirm and reopen. Verify, then restore on a clean profile and complete an authorized edit. |
| Storage interruption | Force failure after dependent writes in Genesis. Recover catalog state after interruption before workspace publication and before restore registration. Retrying restore emits one ownership grant. |
| Preview fidelity | Match exact bytes and SHA-256 at preview, stored version, read-back and backup restore. Test language modes, missing acknowledgments and expiry. |
| Row identity and locks | Link one criterion to the first of two questions. Reorder and prove its projected canonical reference follows the original question. Try AI edits via the locked field and its parent and verify unchanged value and origin. |
| Two tabs and retries | Two saves on the same revision return a success and a conflict. Two confirmations create one review. Lost response retry returns the original receipt. Changed payload with same key fails. |
| Access and lifecycle | Attempt cross-workspace IDs, stale sessions and duplicate restores. Recover a matching unavailable entry without overwriting its old files. |
| Audit integrity | Test changed event payload, changed protocol bytes with untouched events, mismatched draft/receipt, gap, reordering, valid restore and missing external checkpoint. |
| AI output integrity | Reject unknown paths, invalid enums, evidence IDs outside scope and invalid cross-references. Test material group acceptance denial, individual selection, duplicate command retry, outdated proposals and unknown provider outcomes. |
| AI privacy and usability | Inspect outbound payload for field scope, loopback destination and absence of unrelated data. Disable assistance during a run and verify that late results cannot apply. |
| User experience | Complete the Systematic manual journey using keyboard. Verify focus and labels, save conflicts and recovery. Repeat the assisted journey when that feature is ready. |

Prioritize transaction and compatibility checks before visual refinements. Record baseline performance for opening and searching large catalogs, paginating audit history and saving long drafts on the target Windows device. Use bounded queries, explicit indexes and consistent read snapshots. Measure before setting release latency targets.
