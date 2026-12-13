# Nexus Scholar documentation

## Independent Go rewrite

Start with the [rewrite plan and module reports](go-rewrite/README.md). It is the current product direction; the earlier deployment assessment below is historical.

## Current Laravel Go app

- [Local runbook](NEXUS.md): running the research app, data location, and tests.
- [Inception backend](INCEPTION.md): compiler contract, native drafts, preview and Genesis.
- [Python UI walkthrough and React reuse](ui-reference/legacy-python/START-HERE.md): 27 annotated captures and the read-first handoff for Review Refactor.
- [Clickable review prototype and UX test guide](ui-reference/walkthrough/README.md): chat, protocol approval, Discovery and Screening as separate steps.
- This checkout is a local development app. Its SQLite database is the app's own store; it does not replace or sync the live Python harness database.

## Decisions and specifications

- [Final SQLite migration specification](sqlite/nexus-sqlite-migration-spec-final.md): the consolidated planning reference. It supersedes the early draft and separates fixture verification, screening work, and the eventual cutover gates.
- [Laravel Go deployment assessment (archived)](archive/nexus-scholar-laravel-go-deployment-decision.md): the original technology and deployment decision, written before the local Go increments and superseded by the Go rewrite. Evidence for Go as a web layer is not production approval.

## Supporting evidence

| Document | What it describes |
| --- | --- |
| [Python storage audit](evidence/nexus-scholar-audit-partial.md) | Partial source and file-storage review at the pinned Python revision. |
| [Golden-workspace field inventory](evidence/nexus-golden-field-inventory.md) | Observed fixture fields, not an exhaustive runtime schema. |
| [Downstream field inventory](evidence/nexus-downstream-inventory.md) | Source-derived downstream artifact shapes. |
| [M1 native parity](evidence/sqlite-m1-native-parity.md) | Published fixture tests of exact bytes, IDs, lineage, retry and rollback. |
| [M2 screening parity](evidence/sqlite-m2-screening-parity.md) and [Mermaid diagram](evidence/m2-erd.mmd) | Separate prototype for two votes and adjudication. |
| [Sync-lab verification](evidence/synthetic-sync-lab-verification.md) and [schema PDF](evidence/nexus-scholar-sqlite-schema.pdf) | Separate synthetic sync lab; notes synchronization and its database layout, not this app's schema or production research-state sync. |
| [Audit-slice verification (archived)](archive/nexus-audit-verification.md) | Earlier Go audit demo and fixture import checks. |

The original reports are preserved as copies. Their historical paths and references describe the environment that produced the findings. No fixture databases, live research bundles, credentials, or test binaries were gathered.
