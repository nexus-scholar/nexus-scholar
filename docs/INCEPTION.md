# Inception backend: protocol templates and preview

The first increment ports the deterministic Python protocol compiler, not the Next.js screens or the whole Inception wizard. Reference: Python harness commit a0191cc6b9d2eb39f2739aad7b4b808b745dc45d, scholar_protocol/compiler.py and scholar_harness/inception/genesis.py (method block). The Go compiler lives in internal/inception.

## Template contract

- PRISMA_SLR v1: focused synthesis with reproducible search and explicit eligibility. [PRISMA 2020](https://www.prisma-statement.org/prisma-2020) is a reporting reference, not a badge the app awards.
- SCOPING_REVIEW v1: map concepts, evidence types and gaps. Prefer charting and description over imposing a narrow outcome filter. [PRISMA-ScR](https://www.prisma-statement.org/scoping).
- RAPID_EVIDENCE v1: time-bounded focused review. Require explicit acknowledgement of limits and their rationale when the guided draft/confirm layer is built. [Cochrane Rapid Review methods](https://methods.cochrane.org/rapidreviews/cochrane-rr-methods).

Current presets reproduce the Python defaults. Illustrative databases, English, pool targets, and verification choices must be shown and revisable in a future guided flow. A pool-size target is not a retrieval cap. In particular, the legacy rapid preset turns off two-tier screening and two verification checks; this is not a universal rapid-review rule or a recommendation to hide those choices. The native compiler preview supports explicit overrides. The guided layer should prefill a safer default policy and require sign-off on any shortcut, without changing the compatibility compiler.

## Guided and advanced, same data model

The guided layer should capture title, a question, scope/search concepts, eligibility and a template-specific decision: outcome/evidence for systematic, coverage/charting for scoping, shortcuts and justification for rapid. Preview resolves all defaults and shows material restrictions before confirmation. Never generate an inclusion or exclusion rule and silently mark it approved. Advanced mode exposes the same typed draft, with edits to databases, date range, language, screening, extraction columns and verification. Keep one compiler. Distinguish user-entered values from defaults, and save the selected template ID and version plus effective choices beside the finalized protocol. A future template revision starts new drafts and never rewrites old ones.

## API in this increment

The compiler is served by the local research API in `handlers/researchworkspaces`, behind the loopback launch session and CSRF protection:

- POST `/api/v1/research/workspaces/{workspace}/drafts/{draft}/previews` compiles the exact saved draft revision and returns the protocol object plus canonical bytes, fingerprint, effective values, search plan and question references. A client must hash the canonical bytes, not a reserialization of the protocol object. Request- or field-level errors do not write anything.
- POST `/api/v1/research/workspaces/{workspace}/drafts/{draft}/confirmations` approves one preview and stores the immutable protocol version 1 with its receipt and Genesis event.
- GET `/api/v1/research/workspaces/{workspace}/reviews/{review}/protocols/1` reads the confirmed protocol back.

Fixtures compare exact bytes and fingerprints with the pinned Python compiler for each template plus an advanced case. python testdata generation is for development only, not part of the Go runtime. This is compiler parity on those cases, not parity with the entire Python draft wizard or all its input coercions.

## Next backend milestone

Store versioned editable drafts; map guided inputs to the typed intent; bind explicit criterion choices; add confirmation of material limitations; then implement atomic Genesis (review row, first protocol version, audit event, and draft finalization in one transaction). Require explicit confirmation and an unchanged draft revision, make retries idempotent, and keep imported snapshots read-only. Add list/open/edit-review-metadata endpoints. Neither workspace creation from Inception nor the UI is implemented in this increment. Live literature grounding and protocol replacement remain separate work.
