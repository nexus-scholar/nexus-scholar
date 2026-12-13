# Documentation inventory and classification

Audit date: 2026-12-13. Scope: all 106 files under `docs/` (~4.0 MB; 37 JPGs and 1 PDF are binary).
Method: every text document was read, the generated HTML was compared with its fragments, and
current-state claims were checked against the working tree. This file is a temporary audit
artifact; delete it once the cleanup is done.

## Verdicts

| Verdict | Meaning |
| --- | --- |
| **KEEP** | Current authority, contract or runbook. Read first. |
| **KEEP-DESIGN** | Proposal or plan. Useful, but not a description of shipped behavior. |
| **REFERENCE** | Dated evidence or large data reference. Consult targeted sections only; never load wholesale. |
| **ARCHIVE** | Historical or superseded. Move to `docs/archive/` so it cannot poison current context. |
| **TRIM** | Contains duplicated or stale material that should be removed. |
| **UPDATE** | Current and useful, but has specific stale sections to fix. |
| **GENERATED** | Machine output. Regenerate rather than read; never feed to context. |
| **BINARY** | Image or PDF. Not context material. |

## Summary

- ~20 files are current authority/contracts, ~40 are design or reference, ~8 are historical.
- The only outright duplicated content is the first 57 lines of `evidence/sqlite-m2-screening-parity.md`,
  which are byte-identical to `evidence/sqlite-m1-native-parity.md` (including its title).
- The highest poisoning risks are `laravel-go/…deployment-decision.md` (argues the Go rewrite is a
  no-go), `INCEPTION.md` (says drafts/Genesis are still future work), `full-project-review.md`
  (describes the pre-Phase-0 tree), and module reports that reference the removed `nexus/` package.
- Nothing needs deleting for correctness. Archiving plus a few status fixes removes the risk.

## Top level

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `README.md` | 2.8 KB | **UPDATE** | Good index, but it presents the Python-side SQLite spec as "the consolidated planning reference" for this app, contradicting module 07. Rewrite after the archive move. Modified in the working tree by another actor; coordinate first. |
| `NEXUS.md` | 1.2 KB | **KEEP** | Current runbook for `go run .`, `research:serve`, data root and verification. Accurate. |
| `INCEPTION.md` | 4.2 KB | **UPDATE** | Template contract is still useful. The "Next backend milestone" and "API in this increment" sections are stale: durable drafts, Genesis, review metadata, workspace creation and the native preview now exist. Trim to the contract and link to the P3/P5 docs. |

## go-rewrite/

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `README.md` | 4.1 KB | **KEEP** | Entry point for the rewrite plan; accurate module index. |
| `architecture.md` | 6.6 KB | **UPDATE** | Target architecture is current. Line ~46 still says "Move logic out of `nexus/` incrementally"; that package was removed. Also point at the current gate (G2). |
| `feature-map.md` | 6.0 KB | **KEEP** | Durable native/adapter/reference classification. Still accurate. |
| `first-review-ux.md` | 6.2 KB | **UPDATE** | Wireframes are good design intent. The closing paragraph says durable drafts, Genesis and the review overview "depend on G1"; they are now shipped. Replace with a status line. |
| `full-project-review.md` | 11 KB | **UPDATE** | The phased plan is the plan of record (Phases 0-2 done, Phase 3 active). The 2026-12-10 code review describes a tree that no longer exists (legacy `nexus/` demo, launcher-only UI, ~700-line `Research.tsx`, uncommitted state, external fonts). Mark that section historical or move it to an appendix; keep the phases. |
| `Generate-Inventory.ps1` | 3.4 KB | **REFERENCE** | Reproducible generator for the CSV. Keep next to it. |
| `inception-field-map.md` | 6.1 KB | **KEEP** | Legacy tab → proposed destination map. Still a useful design reference. |
| `legacy-ui-analysis.md` | 5.2 KB | **KEEP** | UX analysis of the legacy app and brand; still relevant to the Review Desk work. |
| `nexus-first-review-wireframe.html` | 19 KB | **ARCHIVE** | Archived at `docs/archive/nexus-first-review-wireframe.html`. Static prototype superseded by the shipped React Review Desk. |
| `nexus-scholar-review-desk.html` | 127 KB | **ARCHIVE** | Archived at `docs/archive/nexus-scholar-review-desk.html`. Large branded prototype with simulated confirmation. Superseded; kept only as design history. |
| `python-file-inventory.csv` | 75 KB | **REFERENCE** | Machine-generated mapping of 1,074 Python paths at the pinned commit. Useful for migration/parity questions; never load into context. |
| `validation.md` | 5.7 KB | **KEEP** | The central validation record, including the 2026-12-11 Phase 3 fixture walkthrough. Current. Modified in the working tree by another actor; do not overwrite. |

### go-rewrite/modules

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `01-contracts-workspaces-inception.md` | 11 KB | **KEEP-DESIGN** | Near-term scope (contracts, workspace, drafts, Genesis). Its "Python source" columns are reference; no stale current-state claims except general framing. |
| `02-corpus-screening-authority.md` | 14 KB | **KEEP-DESIGN** | Active Phase 3 design; already updated with the acceptance fixture. Do not touch: modified in the working tree by another actor. |
| `03-discovery-recon-acquisition.md` | 24 KB | **KEEP-DESIGN** | Future G3 scope. Long but precise; consult only when working on discovery. |
| `04-documents-retrieval-evidence.md` | 14 KB | **KEEP-DESIGN** | Future G3/G4 scope. |
| `05-synthesis-reporting-exports.md` | 11 KB | **KEEP-DESIGN** | Future G4 scope. |
| `06-agent-cli-mcp-console-ui.md` | 18 KB | **KEEP-DESIGN** | Future agent/MCP/UI scope. |
| `07-sqlite-storage-migration.md` | 7.3 KB | **KEEP-DESIGN** | Current storage direction. Two stale bits: "Go starter … `nexus/storage.go`" and the M1/M2/sync-lab evidence pointers are still valid. Update the path reference. |
| `08-account-web-sync.md` | 6.6 KB | **KEEP-DESIGN** | Future sync scope. Its "existing Go" paragraph cites `nexus/auth_workspace.go`, `nexus/web.go`, `nexus/project_import.go`, all removed. Update or mark historical. |

### go-rewrite/production

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `README.md` | 3.6 KB | **KEEP** | First-release spec index; still the authoritative scope statement. |
| `core.md` | 12 KB | **KEEP** | Core service/storage/HTTP design; matches the implemented architecture. |
| `delivery.md` | 8.7 KB | **KEEP** | Packets and release gates. Add per-packet status (P0-P4 largely done) rather than rewriting. |
| `p0-contracts.md` | 7.8 KB | **KEEP** | Approval/recovery contract decisions; still normative. |
| `p0-native-slice.md` | 4.6 KB | **UPDATE** | Implementation notes. Line ~5 says "the existing preview endpoint still uses that [legacy] path"; the endpoint now uses the native profile (`compilerVersion = "native-v1"`). One-line fix. |
| `p2-audit-http.md` | 7.6 KB | **KEEP** | Shipped audit HTTP contract. |
| `p3-draft-http.md` | 10 KB | **KEEP** | Shipped draft/preview/confirmation HTTP contract. |
| `p4-backup-restore.md` | 11 KB | **KEEP** | Shipped backup/restore contract, including staging and ownership grant. |
| `p5-approved-protocol-handoff.md` | 4.4 KB | **KEEP** | Frozen read boundary for corpus/search consumers. |
| `ai-inception-milestones.md` | 17 KB | **KEEP** | Active AI plan with M0-M4 status and the 2026-12-11 M4 evidence. |
| `review-desk-ai.md` | 11 KB | **KEEP** | Current AI assistance design. Modified in the working tree by another actor; coordinate before editing. |
| `deployment-desktop-web-sync.md` | 4.9 KB | **KEEP** | New 2026-12-13 deployment proposal; clearly marked proposed. |

## evidence/ (all snapshots from 2026-12-08 unless noted)

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `m2-erd.mmd` | 0.8 KB | **REFERENCE** | Small ER diagram for the M2 screening prototype. |
| `nexus-audit-verification.md` | 1.3 KB | **ARCHIVE** | Archived at `docs/archive/nexus-audit-verification.md`. Describes the legacy demo on port 18745 with Laravel Go v0.2.0 and seeded example. That demo was removed. |
| `nexus-downstream-inventory.md` | 9.9 KB | **REFERENCE** | Source-derived field shapes for downstream Python artifacts. Useful for migration. |
| `nexus-golden-field-inventory.md` | 41 KB | **REFERENCE** | Field-by-field inventory of one golden Python workspace. Valuable but huge; read only the section you need. |
| `nexus-scholar-audit-partial.md` | 13 KB | **REFERENCE** | Partial storage audit of the Python harness. Historical, still migration evidence. |
| `nexus-scholar-sqlite-schema.pdf` | 70 KB | **BINARY** | Rendered SQLite schema diagram (single page). Not context material; keep with the M2 evidence. |
| `sqlite-m1-native-parity.md` | 3.7 KB | **REFERENCE** | Native harness ↔ M1 parity results. |
| `sqlite-m2-screening-parity.md` | 4.5 KB | **TRIM** | Lines 1-57 are byte-identical to the M1 file, including its title. Keep only the "Isolated M2 screening/adjudication slice" section and retitle it. |
| `synthetic-sync-lab-verification.md` | 4.8 KB | **REFERENCE** | Windows verification of the separate web-sync lab. Cited by modules 07/08; keep as evidence. |

## sqlite/

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `nexus-sqlite-migration-spec-final.md` | 50 KB | **REFERENCE** | The consolidated spec for the **Python-side** SQLite migration, not the Go authority store. Module 07 cites it for invariants and fixtures. Add a one-line header saying so (module 07 already explains it), and never read it whole; use a short digest of the invariants. |

## laravel-go/

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `nexus-scholar-laravel-go-deployment-decision.md` | 17 KB | **ARCHIVE** | Archived at `docs/archive/nexus-scholar-laravel-go-deployment-decision.md`. 2026-12-08 assessment whose decision was "use the existing Python engine and Research UI" and "Go engine rewrite: No-go". The project has since chosen the Go rewrite. The framework facts (Laravel Go v0.2.0, Cloud filesystem limits, SQLite/WAL cautions) are still true but can live in a short note. Highest poisoning risk in the folder. |

## ui-reference/

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `legacy-python/START-HERE.md` | 1.6 KB | **KEEP** | Read-first handoff for the Review Refactor. |
| `legacy-python/README.md` | 11 KB | **KEEP** | Annotated journey index with source provenance. |
| `legacy-python/reuse-map.md` | 12 KB | **KEEP** | Screen → component → Go landing point map and acceptance checks. |
| `legacy-python/charting.md` | 9.5 KB | **KEEP** | Charting reference and Go landing point. |
| `legacy-python/contact-sheet.jpg`, `charting-contact-sheet.jpg` | 314 + 461 KB | **BINARY** | Reference images. |
| `legacy-python/screenshots/*.jpg` (35 files) | ~2 MB | **BINARY** | Live and fixture captures 00-31. Reference images, not context. |
| `walkthrough/README.md` | 5.2 KB | **KEEP-DESIGN** | Design-review guide for the clickable prototypes. |
| `walkthrough/Nexus-Scholar-Fieldnotes.html` | 35 KB | **KEEP-DESIGN** | Clickable prototype pending the design gate; archive afterwards. |
| `walkthrough/Nexus-Scholar-Walkthrough.html` | 23 KB | **KEEP-DESIGN** | Earlier prototype, kept for comparison; archive after the gate. |

## codebase-map/

| File | Size | Verdict | Why / action |
| --- | --- | --- | --- |
| `fragments/*.html` (15 files) | ~250 KB | **GENERATED** | Current diagrams generated from the working tree on 2026-12-13. They are the source pieces. |
| `index.html` | ~319 KB | **GENERATED** | Single-file assembly, regenerated 2026-12-13 17:03 after the last fragment update; current. Never read it whole or feed it to context. |

## Proposed cut plan

**Stage A - zero-risk edits (no file moves).**
1. Trim `evidence/sqlite-m2-screening-parity.md` to its M2 section and retitle it.
2. Fix the stale status sections: `INCEPTION.md`, `first-review-ux.md`, `p0-native-slice.md`, `architecture.md`.
3. Add a "Historical - Python-side, not the Go plan" header to the SQLite spec and the deployment decision.
4. Regenerate `codebase-map/index.html` from its fragments.

**Stage B - archive (move under `docs/archive/`, keep bytes and a short README explaining status).**
1. `laravel-go/nexus-scholar-laravel-go-deployment-decision.md`
2. `evidence/nexus-audit-verification.md`
3. `go-rewrite/nexus-first-review-wireframe.html`, `go-rewrite/nexus-scholar-review-desk.html`
4. `ui-reference/walkthrough/*` after the design gate.

Moving files breaks relative links (module 07 → SQLite spec, module 08 → sync-lab evidence), so the archive README should record old paths.

**Stage C - summarize.**
1. A one-page digest of the SQLite spec's invariants that still apply to the Go store.
2. A data-reference index for the three big inventories (golden fields, downstream, Python file inventory): what each contains and when to consult it.
3. Rewrite `docs/README.md` as the map: authority → design → reference → archive, with a "do not load wholesale" note for the generated and data files.

**Do not cut:** `NEXUS.md`, `go-rewrite/README.md`, `validation.md`, `feature-map.md`, the shipped P2-P5 contracts, `ui-reference/legacy-python/*` text, the screenshots, and the parity/inventory evidence. They are either current contracts or compatibility evidence the migration still cites.

## Execution record (2026-12-13)

- **Stage A done:** the M2 parity document now contains only its M2 section; stale status sections were fixed in `INCEPTION.md`, `first-review-ux.md`, `p0-native-slice.md` and `architecture.md`; scope headers were added to the SQLite specification and the deployment decision; the audit-verification note is marked historical.
- **codebase-map:** the running generator rewrote `index.html` at 17:03, after the last fragment update, so no manual regeneration was needed.
- **Stage B done:** four documents moved with `git mv` into `docs/archive/`, which has its own index. Links in `docs/README.md`, `go-rewrite/README.md` and `inception-field-map.md` were updated.
- **Deferred:** `ui-reference/walkthrough/*` stays in place until the design gate is passed.
