# Native harness ↔ M1 SQLite parity

Date: 2026-12-08 (UTC)  
Audited source commit: `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`

## Source of truth

The native fixture was generated in a disposable directory, not by the M1 fixture generator:

```powershell
uv run --offline --no-sync nexus-scholar init 'Parity Fixture' --scaffold-only --dir $env:TEMP\nexus-parity-native
uv run --offline --no-sync nexus-scholar accept-corpus --workspace $env:TEMP\nexus-parity-native --ris $env:TEMP\nexus-parity-native\input.ris
```

The only input was a deterministic one-record RIS file. Native output included `project.json`, `protocol.json`, `audit/artifact_registry.json`, `literature/verified.json`, a native raw RIS copy, and one accepted corpus artifact.

## Reproducible parity run

```powershell
uv run --offline --no-project python parity_native.py `
  $env:TEMP\nexus-parity-native artifacts\native-parity.sqlite3
uv run --offline --isolated --with pytest python -m pytest -q
```

Observed parity result:

| Check | Native | SQLite | Result |
|---|---:|---:|---|
| accepted artifact IDs | 1 | 1 | exact set |
| studies | 1 | 1 | equal |
| source records | 1 | 1 | equal |
| captured source files | 4 | 4 blobs | exact bytes and `sha256:` digests |
| artifact run lineage | native `RUN-…` | same `RUN-…` | equal |
| database verification | — | `OK`, 11 tables, no FK violations/bad blobs | pass |

The first import was `IMPORTED` (1 artifact, 4 blobs); the second was `REUSED` with the same workspace and manifest hash and no row growth. A copied native workspace with its registry digest changed to 64 zeroes was rejected; migration/blob counts remained `[4, 4]`, proving transactional fail-closed behavior.

## Isolated importer change

`nexus_m1.py` now prefers the native artifact payload's `protocol_fingerprint` and registry `run_id`, while retaining the generic canonical-hash fallback for synthetic M1 fixtures. No active checkout file was modified. `parity_native.py` is a separate reproducible assertion harness.

## Scope limits

This proves parity for the native `init --scaffold-only` plus `accept-corpus --ris` path and a deterministic RIS record. It does not prove screening decisions, approval/revocation, provider adapters, concurrent writers, or a live-workspace cutover; those remain later milestones. The native workspace also emitted the expected Windows “copied skill” warning because symlinks were unavailable, which does not affect the corpus artifact.

## Multi-record extension

The same genuine harness workflow was rerun with three RIS records: two records for one DOI/study and one record for a second study. Native output reported **2 studies from 3 records**. The native corpus contained 2 stable study IDs, 3 stable record IDs, and two source-record IDs under the deduplicated study. The isolated importer matched those exact values and hashes:

```text
first:  IMPORTED, artifacts=1, blobs=4, studies=2, records=3
repeat: REUSED, same manifest hash, no row growth
verify: OK, 11 tables, no FK violations or bad blobs
broken registry: rejected; migration/blob counts stayed [4,4]
```

`agent_screen.py prepare --batch-size 2` then produced one native `batch_001.json` containing the two deduplicated studies and a real screening binding (`screening_run_id`, protocol fingerprint, corpus fingerprint, preparation run ID). This confirms the native producer can supply a multi-record corpus and screening batch. An isolated M2 authority implementation was **not** claimed in this run: dual reviewer authorization, disagreement/adjudication state, decision publication, and revocation semantics remain unimplemented and must be a separate milestone before any authority or cutover work.

## Isolated M2 screening/adjudication slice

The prototype now includes `m2_screening.py` and `test_m2_screening.py`. It loads the native batch binding, records two authorized reviewers' sealed decisions with hashes and audit rows, prevents duplicate mutation, resolves agreement without adjudication, and requires the `adjudicator` role plus rationale for conflicts. Unauthorized adjudication and incomplete conflict resolution fail transactionally. **2 M2 tests passed**; native batch load inserted 2 items; schema diagram: `artifacts/m2-erd.mmd`.

This is fixture-only shadow state, not live authority. Approval, publication, revocation, reveal scheduling, operational identity, and hosted integration remain unimplemented.
