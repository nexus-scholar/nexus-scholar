# Architecture and build order

## Decisions to build against

1. **One Go engine, several adapters.** No Laravel, HTTP, React, network or Python imports in domain packages. One set of deterministic rules for desktop web UI, CLI, MCP and optional hosted services. Allocate by invariant/transaction boundary, not by mirroring Python folders line for line.
2. **Local-first is a product requirement, not a database toggle.** New workspace, protocol creation, offline imports, adjudication, audit, and local export work while disconnected. Network-dependent calls fail explicitly or queue; no background account dependency. Python not installed is a release test.
3. **One writer of official research state per workspace.** Independent Go owns new workspaces. Imported legacy evidence remains read-only until explicit audited migration. Optional services supply evidence or recommendations, not approvals, screening votes, final events or publication heads.
4. **Preserve meaningful contracts, not accidental implementation details.** Match exact canonical bytes, criterion and stable study identities, artifact availability/lineage, refusal semantics, and documented decision outcomes. File layout and internal routing can change. If semantics intentionally change, use a new version and a migration note; never silently change a fingerprint.
5. **Keep scope real.** Don't port unsupported or parked modules as if they were production features. Document read-only imports, scoped review-template limits, pluggable compute, sync stages, and source/version dependencies.

## Proposed layout and dependency graph

```text
cmd/nexus                    # local CLI/headless, no hosted auth required
cmd/nexus-web                # Laravel Go entrypoint; desktop and hosted config
internal/contract            # schemas, IDs, canonical bytes, artifact/refusal model
internal/review              # catalog, Inception, protocols, review metadata
internal/discovery           # queries, providers, recon and acquisition decisions
internal/corpus              # adapters for source files, dedup, accepted corpus
internal/screening           # assignment, votes, reveal, adjudication, approval
internal/documents           # hashes, text extraction interface, evidence spans
internal/analysis            # extraction, graph, verification, claim/synthesis logic
internal/publication         # verified generation, immutable export views
internal/app                 # commands/queries, transactions, explicit actor policy
internal/store/sqlite        # concrete local repository and job/outbox adapters
internal/adapter/{provider,compute,legacy,identity,sync}  # replaceable I/O
routes, handlers, resources  # Laravel Go / React, presentation only
```

```mermaid
flowchart TD
  Desktop["React and local CLI/MCP"] --> App["Go commands and queries"]
  Web["Laravel Go web account/sync"] --> Authority["Typed authenticated messages"]
  Authority --> App
  App --> Review["Workspace, Inception, protocol"]
  App --> Corpus["Discovery, import, accepted corpus"]
  App --> Screen["Screening, human approvals"]
  App --> Evidence["Documents, extraction and verification"]
  App --> Publish["Synthesis and publication"]
  Review & Corpus & Screen & Evidence & Publish --> Contract["IDs, versioned contracts and provenance"]
  App --> Repo["SQLite workspace repository"]
  Repo --> Data["Immutable blobs + authority ledger"]
  Corpus & Evidence -.optional evidence providers.-> Providers["External HTTP or local compute"]
```

The layout is an extraction target, not an instruction to disrupt the current starter. Move logic out of `nexus/` incrementally behind typed API adapters. Keep `internal/inception` comparison fixtures. Use context-aware ports for clock/IDs, SQLite transaction/query scope, work queue, blobs and provider/compute. Prefer explicit typed result/error contracts and no filesystem directory crawling from HTTP handlers for linked workspaces.

## Decision gates in priority order

| Gate | Deliverable | Required proof before advancing |
| --- | --- | --- |
| G0 Evidence freeze | Keep Python commit and fixture hashes; capture a conformance manifest for supported behaviors by module. Record intentional divergences. | Reproducible offline tests and repeated canonical outputs; no live data needed. This documentation is the map, not gate clearance. |
| G1 Native local review | Workspace list/open/edit metadata + versioned Inception drafts, preview, Genesis for the three templates. First protocol and audit event created atomically. | Byte/fingerprint parity where compatible; confirm-only mutation; stale drafts, duplicate confirm, cross-workspace denial and restart tests. |
| G2 Import and screening | Native RIS/NBIB corpus, dedup/provenance, batches, decisions/reveal/adjudication and approved local publication. Start with offline files, not live search. | Multiple-source and difficult dedup parity; append-only audit, scoped roles, refusal and crash/rollback tests; one end-to-end run with Python absent. |
| G3 Discovery and document pipeline | Reproducible live-provider adapters verified with offline recordings; document manifests, acquisition policy, extraction/verification and evidence spans. Optional compute plug-ins. | Offline replay, partial/error/resume behavior, exact hashes, citation-span checks; provider-dependent capabilities never claimed when disabled. |
| G4 Evidence, synthesis, UX and distribution | Verified claims, deterministic deliverables, streamlined React workspace flow, portable installation with no Python prerequisite. | Goldens and independent browser/CLI/MCP journeys; review signing/permission boundaries; document loss/unsupported numerical methods rather than claiming parity. |
| G5 Hosted pilot | Account linking and read-only published results; follow with revisioned sync for notes. Higher-risk writes remain explicit proposals until proven. | Realistic two-device disconnect/reconnect/conflict and fault tests, revocation boundaries, backup+restore, authorization checks, no shared DB files. |
| G6 Controlled migration | Per-workspace Python take-over, only on separately approved workspaces. | Read-only preflight, frozen input, all compatibility gates, recovery drill, rollback path and no overlapping authority. |

Order between G3/G4 may overlap after G2, and existing read-only imports remain useful throughout. **My recommendation for the very next coding task:** G1 persisted drafts and an idempotent Genesis transaction, then the first full local review flow. Starting web sync before local authority is stable would force the team to redesign what a synced action means.
