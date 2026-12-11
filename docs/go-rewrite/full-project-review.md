# Full project review and phased plan · 2026-12-10

Scope: the whole repository at this checkout (Go backend, React frontend, tests, docs and local scripts). This review records what was inspected and run, not a claim of production readiness.

- **Size:** 88 Go files / 11,015 lines (52 production, 36 test files, 88 test functions); 8 TS/TSX files / 1,759 lines; 43 Markdown documents / ~3,000 lines.
- **Checks run:** `go test ./...` passed for every package; `go vet ./...` clean; `npm run types:check` (`tsc --noEmit`) clean.
- **Coverage:** `internal/inception` 83.7%, `internal/workspace` 77.0%, `handlers/researchworkspaces` 30.9%, `internal/localauth` 23.3%, `nexus` 18.8%.

## Idea

Nexus Scholar is a local-first research engine. A researcher creates a workspace, writes a review protocol (Inception), previews the exact compiled protocol, approves it, and receives an immutable version-1 protocol plus a hash-chained audit trail. Backup and restore move a workspace between installations without a cloud account. Laravel for Go provides the local web shell and React UI; Python is a reference implementation and legacy import source only.

**Strengths.** The authority model is unusually clear: one writer per workspace, approval bound to exact bytes, and no claim that approving a protocol executes a search. The status **Planned, not run** is enforced in code and tests. The audit design is honest about being tamper-evident, not tamper-proof. Local-first is treated as a product requirement rather than a slogan.

**Main risk.** The product name and documentation promise a full research lifecycle, but the code is currently the protocol-authoring and audit kernel. Literature search, screening, extraction, synthesis and AI are documentation only. The rewrite plan spans eight modules and six gates; the scientific value of Nexus depends on the later modules.

## Code review

### Well built

**Storage and audit core (`internal/workspace`).**
- Catalog plus per-workspace SQLite, provisioning claims and operation markers so interrupted creates reconcile instead of silently attaching or overwriting directories (`store.go`).
- Creation receipts bind workspace ID, name, owner, operation and Genesis event hash; tampering plus re-hashing is still rejected (`checkReceipt`, `store_test.go`).
- Audit verification checks sequence, encoding, hash, canonical envelope, workspace binding, previous-hash linkage, UTC timestamps and Genesis protocol/draft/receipt bindings (`audit.go`).
- Authority-changing writes take the write lock, re-verify the chain, then check the idempotency receipt inside the transaction (`drafts.go: writeDraft`).
- Draft revisions are immutable with optimistic concurrency, replayable receipts and digest checks on read.
- Confirmation writes review, protocol version, audit event, draft state and receipt in one transaction; injected failures leave no partial rows.
- Backup uses `VACUUM INTO` on a consistent snapshot, re-verifies integrity, schema, audit and identity before packaging. Restore is a durable staged state machine with an idempotent ownership-recovery event and startup reconciliation.
- ZIP handling is hardened: exact two-entry allowlist, duplicate/encrypted/traversal entries rejected, size bounds, digest and Genesis binding checks.

**Security boundary (`internal/localauth`).**
- Loopback-only binding, Host validation against DNS rebinding, peer loopback check, Origin checks on writes.
- One-time launch secret in a URL fragment, removed from history, hashed at rest, single use, one-minute expiry.
- Session regenerated on exchange, bound to a per-process instance secret, two-hour expiry, HttpOnly/SameSite=Strict cookies, framework CSRF, CSP and referrer policy on the launch page.
- Actors always derive from the server session, never from headers or request content.

**Compiler (`internal/inception`).**
- Byte-exact parity with Python goldens for four legacy and three native fixtures, including canonical ordering, ASCII escaping and float formatting.
- Strict decoding: duplicate keys, unknown fields, trailing JSON, case-smuggled native-only fields, server-assigned identity fields.
- Stable question row IDs are projected to positional RQ1..RQn at preview time and criterion links follow the original question through reordering.
- Language scope resolution with provenance (`researcher` vs `template`) and deterministic normalization.

**Tests.** Adversarial rather than happy-path: tampering, gaps, swapped databases, cross-actor access, replay after restart, concurrent saves and confirmations, injected receipt failures, malformed packages, stale previews, expiry, symlinked or missing workspace directories. The test suite is the strongest part of the project.

### Weaker

1. **Two parallel stacks with duplicated concepts.** `nexus/` is a legacy demo (its own session login, users/workspaces/memberships, RIS audit, native import) while `internal/workspace` plus `handlers/researchworkspaces` is the real engine. Both are mounted in the launcher. The legacy routes are blocked only because `nexus/storage.go: origin()` compares against `SERVER_PORT`, which is unset in launcher mode: accidental protection, not a designed boundary.
2. **The research UI is only reachable through the launcher.** `main.go` routes any argument to `bootstrap.Options()`, which does not register the research routes. `go run . serve` serves the legacy demo, not the product. Add a research serve mode.
3. **Very large frontend components.** `Research.tsx` is ~700 lines of dense JSX; split it into an API client, draft editor, protocol preview/confirmation, restore panel and workspace list. TS types duplicate Go structs with no contract test between them.
4. **Repo hygiene.** The research feature is uncommitted: dozens of untracked files and modified docs. The root README is still the Laravel starter readme.
5. **Offline-first versus external fonts.** `resources/views/app.html` loads Instrument Sans/Serif from `fonts.bunny.net`; an offline-first product should bundle them.
6. **Per-write full-chain verification is O(n).** Correct as an integrity gate, but total cost grows quadratically with history. `List` also verifies every workspace database on each call.
7. **Housekeeping and hardening.** Expired previews and abandoned restore staging directories are never cleaned (the latter is documented); `http.Server` sets only `ReadHeaderTimeout`; workspace creation uses `r.Bind` while draft/command endpoints use strict decoders; PBKDF2-SHA256 at 180k rounds is acceptable but not Argon2id; backups are unencrypted (documented).
8. **Coverage is uneven by layer.** `localauth` (23%), `nexus` (19%) and handlers (31%) rely on the PowerShell end-to-end script and feature tests. `Serve`, `openBrowser` and the launch exchange are security-critical and deserve direct tests.

## Documentation

The docs are exceptional in one specific way: they distinguish what is implemented, proposed and unproven. "Planned, not run", the checkpoint limitation, the unencrypted-backup limitation and the Python-only analysis are honest. They are also long relative to the code and many documents are proposals; readers must keep that distinction in mind.

## Verdict

A serious foundation with a rigorous, secure core and an honest roadmap. The manual slice (workspace, draft, preview, exact confirmation, audit, backup/restore) is real and tested. The gaps are integration and product, not concept: the duplicated legacy stack, the launcher-only UI, uncommitted state, the monolithic frontend, and the unbuilt research workflow (search, screening, synthesis, AI).

---

# Phases

## Phase 0 · Stabilize the repository

- Commit the current state in logical chunks.
- Replace the root README with a Nexus readme.
- Remove the legacy demo from the launcher path (or gate it explicitly).
- Add a research serve mode so the product UI runs at a fixed port in development.
- Bundle the fonts locally instead of loading them from `fonts.bunny.net`.

Done when the worktree is clean, `go test ./...` passes, and the Research UI runs with one command.

## Phase 1 · Make the integration maintainable

- Split `Research.tsx` into `api.ts`, `DraftEditor`, `ProtocolPreview`/`ConfirmPanel`, `RestorePanel`, `WorkspaceList` and shared primitives; no page component above ~250 lines.
- Contract-test the TS types against Go response fixtures.
- Unify strict JSON decoding across handlers.
- Add server timeouts and `MaxHeaderBytes`.
- Purge expired previews and abandoned restore staging directories on startup with a grace period.

## Phase 2 · Remove scaling cliffs

- Cache workspace verification for `List` instead of re-opening every database.
- Add a verified-tail checkpoint so writes do not re-verify the chain from sequence 1.
- Benchmark a synthetic chain of ~10k events.

**Status 2026-12-11: done.** Workspace verification is cached by catalog and file identity (database, marker, sizes, modification times) and re-runs on any change. The audit checkpoint is in-process only, so it never outlives the verification that produced it; the prefix is still checked for sequence, stored hash and linkage, and a mismatched tail falls back to full verification. `BenchmarkAuditVerification` at 10,000 events: full ~330 ms, checkpointed ~95 ms (3.5x), allocations 4.5x lower.

## Phase 3 · Corpus import and screening foundation

- Native RIS/NBIB import into the authoritative workspace store: exact original bytes, source records, dedup identity, accepted-corpus snapshot.
- Screening records: assignments, independent votes, reveal, adjudication, with audit events in the same transactions.
- One end-to-end journey: workspace, protocol, confirmation, source import, screening, updated review state.
- Meet the G2 acceptance criteria in `architecture.md`; keep AI out of the critical path.

## Phase 4 · Earn the audit claim for real data

- Optional encrypted backups.
- An independent checkpoint mechanism so verification detects truncation or full-chain replacement.
- An offline verification bundle with protocol and draft bytes, not just the event log.

## Phase 5 · Then AI, sync and breadth

Only after Phase 3: the assisted drafting increment (local model adapter, typed proposals, decision receipts), then accounts and sync per module 08.

## Alternatives rejected

| Option | Why not now |
| --- | --- |
| Deepen the kernel (amendments, more protocol versions) | Diminishing returns; no new user capability. |
| Build AI drafting next | The manual gate must not depend on it, and without corpus/screening it leads to a dead end. |
| Port legacy import/cutover | A G6 concern that needs a stable native authority model first. |
| Polish the UI broadly | The Phase 1 refactor captures most of the maintainability benefit for less cost. |

Explicitly avoid: migrating prototype tables in place, dual Python/Go writers, sync before local authority is exercised by real workflows, and exposing more templates before the Systematic journey includes sources and screening.
