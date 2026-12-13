# Review Desk, Inception and AI assistance

## A researcher’s first session

1. Create or open a workspace. Start a Systematic review. The template suggests a method and exposes any restrictions it introduces. Scoping and Rapid enter the native UI after their complete preview and acknowledgment journeys pass.
2. Start manually, paste a research brief, or choose **Draft with AI**. A beginner can start with a topic and a goal. An experienced researcher can paste a structured brief and lock fields they have already decided. The same structured editor supports both.
3. AI prepares questions, a suggested scope, eligibility, terms and optional extraction fields. If an unknown materially changes the design, it asks a focused question or shows alternatives. It may leave a field unset. The researcher sees a usable first draft plus a short list of decisions that need attention.
4. Review wording changes in groups. Decide any change that affects which literature, studies, outcomes or evidence will be considered. Edit any suggestion in place. See what came from the template, the researcher or an AI proposal that was accepted.
5. Preview the exact compiled protocol. Check effective restrictions, provenance and remaining acknowledgments. Confirm and open the review. The receipt links protocol version 1 to the reviewed draft.

For a topic such as multispectral UAV weed segmentation under sensor faults, AI could draft separate questions for missing bands, band misregistration and cross-sensor shift. It could propose extraction columns for sensor, spectral bands, failure setting, held-out split and reported metric. Whether to include synthetic faults, allow studies without field-level holdout or restrict publication language remains a research decision. Without verified sources, the app labels the draft as based on the brief.

## Screen contracts

Keep the original Nexus typography and palette, workspace register, readiness checklist and protocol ledger. Keyboard users can add/reorder rows, jump from a check to its field, operate the suggestion view and recover focus after confirmation. Preserve local edit state after server errors. Use visible saved, pending, blocked and verified labels with text.

| Screen | Essential views and actions |
| --- | --- |
| Workspaces | List with available and unavailable states. Create, open, back up and recover. List drafts and confirmed reviews separately with last edited time. |
| Inception | Basics, Methods and eligibility, Search and terminology, Extraction and verification. Separate suggestion panel with field diff, scope impact, missing information and manual action. Show template and version pin, optional reconnaissance status and persistent readiness. |
| Protocol preview and read-back | Effective settings, their origins, inclusion boundaries, warnings, **Planned, not run** status, draft revision, fingerprint and explicit confirmation. Show that approval creates immutable version 1 and offers no in-place correction in this release. |
| Audit | Readable chronology with actor or system origin, a Genesis receipt link, verification status and offline export. |
| Settings | Assistance-by-import is the M3 mode: no model endpoint or credential is configured. The researcher copies a prompt into an external model themselves and pastes the response back; Nexus stores no provider credential and sends nothing automatically. A real adapter remains deferred. |

## Field and authority rules

| Group | Structured content | AI contribution and acceptance |
| --- | --- | --- |
| Basics | Title, lead/venue, template, topic, scope, multiple questions, facet, evidence type, synthesis intent. | Draft from brief. Never infer researcher identity. Material changes to questions, scope, template or evidence need a decision. |
| Methods | Unit of analysis, paradigm and framework, out-of-scope boundaries, evidence expectations and rationale. | Suggest approaches and explain tradeoffs. Template pins and compiler rules define allowed values. Researcher chooses method or keeps the visible template default. |
| Search | Databases, date/language limits, access preference, pool constraints, concepts, synonyms, Boolean intent and seed references. | Suggest synonyms or draft search logic. Treat term/operator changes, constraints and seeds that affect retrieval as material. A seed must be user-supplied or independently resolved before inclusion. Show verified metadata distinctly from suggested text. |
| Eligibility | Inclusion/exclusion rows, links to questions, reason categories and screening policy. | Suggest rules with rationale and examples. Every material rule needs explicit acceptance or edit. Preserve rejection and withdrawn decisions in history. |
| Extraction and verification | Typed fields, required status, fallbacks, screening stages, retractions, funding/conflict and reproducibility checks, trust settings. | Produce candidate fields and flag inconsistencies. Confirm material verification and screening changes individually. Advanced settings that lack downstream enforcement stay marked as planned. |
| Explore and Direction | Researcher brief, preliminary search records, provider failures, evidence links, stale status, chosen direction, decision or explicit skip. | V1 supports manual references and clearly labeled brief-based proposals. Live search and semantic reconnaissance require separate provider adapters and evidence contracts. Facts and citations require a verified record. |

Keep author intent separate from effective protocol and transport metadata. Every editable collection uses stable row IDs. Record source of each value as researcher-entered, template-derived or accepted proposal, with template or proposal ID. AI-generated wording that the researcher edits remains linked to the original proposal plus the edit decision. Rejected, pending and stale suggestions stay outside the effective protocol. A material suggestion cannot enter the protocol through an indirect field, such as a rewritten summary or changed operator. The application determines materiality from allowed operation and affected fields. A language model cannot declare its own change low impact.

## AI request and proposal contract

Expose an asynchronous application service with one configured local-model adapter and an in-process deterministic fake for tests. A remote adapter is deferred. The proposal contract stays independent of the provider.

- **Request** carries draft ID and base revision, template version, language, explicitly selected fields and verified evidence IDs, and a bounded context snapshot. Deliver brief-to-draft first with a field selection. Separate improvement and gap review modes are deferred.
- **Output** is versioned JSON containing clarification questions, warnings and named proposal operations. Each proposal has an allowlisted field or collection operation, a stable target reference, typed candidate value, concise rationale, assumptions and optional evidence IDs drawn from the input. The service generates IDs, validates bounds and cross-references, rejects unknown fields and separates malformed output from valid empty output. Avoid arbitrary JSON Patch and executable output.
- **Provider state** runs through queued, running, succeeded, failed or cancelled. Make the captured draft revision immutable for the run. A result can finish after an edit, but it is labeled stale. V1 requires rerunning against the new revision before applying. A completed run has no power to modify draft fields. Cancellation prevents accepting subsequent output even if the provider finishes. Restrict one active run per draft by default.
- **Decision command** names selected proposal IDs and action (accept, accept with edit, reject), expected draft revision, exact value for edits and optional dismissal of the remaining proposals. Apply eligible acceptances in one transaction with a single new draft revision, decisions, audit and receipt. Show a diff before group acceptance of cosmetic changes. Material proposals require individual choices, even when submitted together. Reject contradictory operations and revalidate the resulting draft. Pending, blocked, stale and invalid operations never enter the preview. The manual path can preview with unfinished or failed assistance. See [P0 disposition rules](p0-contracts.md#5-proposal-disposition).
- **Failure handling** limits body and output size, duration, concurrency and retry count. Retry a transient provider error only where delivery and billing behavior make it safe. A timeout after delivery with unknown outcome becomes an uncertain failure and requires explicit retry unless the provider guarantees idempotency. Resume manual editing immediately. Configuration, credentials, schema, policy and quota failures are actionable UI states.

## Settings and privacy

Current M3 mode is assistance-by-import: there is no configured endpoint, model, credential, or connection test. The researcher transfers text both ways themselves — a visible copy-prompt (brief plus saved-draft fields, contract-v1 schema, locked-field and evidence rules) pasted into an external model, and the model's JSON response pasted back. Import runs the same server validation, lock checks, and size caps as the deterministic fake, with honest provenance (`pasted-response`, self-reported model label, server-owned `copy-prompt-v1`). Nothing leaves the device automatically. A loopback or remote adapter — configured endpoint/model, bounded outbound requests, redactable errors, disable-cancels-running — remains deferred until a later milestone chooses it. Provider profiles, remote credentials, appearance settings and editable storage locations are deferred.

Assistance is off by default. Show the model destination and exact outgoing scope before sending. Use the selected brief and minimum needed draft fields. Exclude raw files, hidden workspace fields, other workspaces, credentials and unrelated audit content. Each request rechecks the current policy before sending. Model output and source metadata are untrusted data. Delimit them, give the model no tools and enforce the schema and authority rules outside the model.

Retain provider/model ID, prompt template version, input digest, output validation outcome, timings and usage if reported. Do not retain raw provider prompts or raw responses by default. Preserve validated proposal values and the decisions needed to explain an accepted protocol. Provider retention cannot be guaranteed by local deletion. Connection testing is explicit and uses a fixed test payload with no draft content. Show actual or unknown usage and cost according to reported metadata. Budgets use input/output limits and refuse an unbounded request.

## Evaluation and acceptance

Start with a small frozen set of synthetic Systematic briefs, including novice and advanced cases, an underspecified question, a conflicting restriction, misleading text and unsupported references. Measure editing time and number of changes alongside manual drafting before claiming a benefit. Broader comparative evaluation across templates and languages is deferred.

Assisted release gates: no provider output can authorize a write, no unresolved reference appears as verified, declined or stale proposals never enter protocol bytes, and the search-provenance fixture passes through the UI and stored records. The manual release has its own offline gate and never waits for AI.
