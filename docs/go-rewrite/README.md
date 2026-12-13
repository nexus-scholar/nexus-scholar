# Nexus Scholar: independent Go rewrite

**Product direction, 2026-12-09:** Build a local-first research engine in Go. A new review is created, opened, executed and audited by Go without Python, a cloud account, or a hosted process. Laravel Go supplies local web/UI integration and an optional hosted account/sync layer. Python is a reference implementation and a legacy import source, not the authority for new Go reviews. This direction supersedes the earlier thin-control-plane recommendation **for this Go project**, not the safety gates for an older Python workspace.

## Where to start

- [Architecture and staged build](architecture.md): module boundaries, interoperability rules, sequencing, and release gates.
- [First-release production specification](production/README.md): workspaces, audit trail, Inception, protocol, settings, and AI assistance.
- [First review wireframes](first-review-ux.md): workspace list, saved drafts, protocol preview, Genesis confirmation, and review overview.
- [Legacy UI analysis](legacy-ui-analysis.md) and [interactive Review Desk](../archive/nexus-scholar-review-desk.html) (archived prototype): original Nexus brand applied to the draft, protocol and review workflow.
- [Inception field map](inception-field-map.md): legacy tab inputs, generated information, and proposed destinations in the Review Desk.
- [Feature and runtime catalog](feature-map.md): what goes native, what is optional, and what must not be claimed as already implemented.
- [Tracked-file and test inventory](python-file-inventory.csv): machine-generated mapping of Python engine, schemas, UI, tests and repo-support assets at the selected revision. [Generator](Generate-Inventory.ps1).
- [Validation record](validation.md): what was run versus inspected.

## Module reports

| Report | Owns |
| --- | --- |
| [01 Contracts, Workspaces and Inception](modules/01-contracts-workspaces-inception.md) | Workspace identity/creation/opening, protocol/schema contracts, draft and Genesis. |
| [02 Corpus, Screening and Authority](modules/02-corpus-screening-authority.md) | Native imports, accepted corpus, eligibility decisions, pairing/approval, publication head. |
| [03 Discovery, Recon and Acquisition](modules/03-discovery-recon-acquisition.md) | Fielded queries, providers, retrieval/recall, recon reasoning, permitted full-text acquisition. |
| [04 Documents, Retrieval and Evidence](modules/04-documents-retrieval-evidence.md) | Parsing/OCR, indexes, embeddings, graph, extraction and verification. |
| [05 Synthesis, Reporting and Exports](modules/05-synthesis-reporting-exports.md) | Matrix, evidence-backed claims, reproducible reporting and integrations. |
| [06 Agents, CLI, MCP, Console and UI](modules/06-agent-cli-mcp-console-ui.md) | Tool/adapter contracts, UX surface, orchestration and packaging. |
| [07 SQLite, Storage, Migration and Recovery](modules/07-sqlite-storage-migration.md) | Authoritative store and transaction design, evidence blobs, restore and import gates. |
| [08 Accounts, Devices and Web Sync](modules/08-account-web-sync.md) | Offline mode, hosted memberships, replication and conflict rules. |

## Scope and evidence

Source: pinned local `nexus-scholar-harness-demo` at `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`. The older `nexus-scholar-harness` checkout at `0baf22e` is an ancestor; it is not an independent feature stream in this audit. Remote tracking changes and live research workspaces were not pulled or read. The local Laravel Go starting point is `251e0af`; existing prototypes and guides are linked separately in the [project docs index](../README.md).

Each module report identifies code and test evidence. The inventory maps **tracked paths**, not a claim of branch-by-branch verification or finished Go parity. Python workspace outputs, historical docs, caches, installed dependencies, secrets and live files are not part of the mapping. Cross-cutting files get a primary report for navigation even when more than one module consumes them. Native Go designs and staged release gates are proposals; this is a documentation deliverable, not an implementation or a live migration.
