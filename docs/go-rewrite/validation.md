# Validation record · 2026-12-09

- **Scope:** Windows local workspaces. Reference Python commit `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`, older checkout `0baf22e` confirmed ancestor. Go app `251e0af` prior to docs-only change. No tracked Python source changes and no pull/upgrades.
- **Audit:** Eight reports inspect selected relevant implementations and assertions across Python source packages, tests and React app. The generated inventory contains **1,074 distinct tracked paths**, including all **265 files under src/**, **424 under tests/** and **187 under apps/**. Other included paths cover skills, spec, integrations and build/deploy assets. Ownership is a primary navigation label, not exhaustive per-function classification. Research workspaces and historical material are excluded.
- **Python execution 1:** 583 cases collected and run to completion, **582 passed, 1 skipped**, exit 0. Selection: tests/inception, tests/authority, tests/console/test_inception_api.py, tests/console/test_workspaces_api.py, tests/test_protocol_identity_conformance.py, tests/test_contract_artifact_chain.py, tests/mcp and tests/recon.
- **Python execution 2:** **480 passed**, exit 0, covering tests/kits/search plus graph builder/export, PDF validator, unit claim citation/effective method/graph/matrix stages and console export API (see exact command below). The runs do not prove live provider behavior, external compute parity or every listed test.
- **Test setup:** The pinned .venv initially failed with "No module named pytest". The reruns kept that interpreter and appended the older local checkout's dev site-packages for pytest and any missing test dependencies. No packages downloaded or installed, no network overrides, and pytest cache/bytecode writes disabled. Both suites emitted a Starlette/AnyIO deprecation warning. Module reports separately distinguish source-inspected test evidence from an executed test.
- **Go execution:** Existing .\verify-local.ps1 passed, including the Go suites, isolated SQLite migrations, template catalog and read-only preview against the existing Python fixture, invalid intent, demo auth/workspace isolation, legacy RIS flow, native import replay and altered-bundle refusal. This is existing Go implementation coverage, **not Go parity for proposed modules**. No new React code or application implementation was added.

## Reproduce the focused Python runs on this Windows setup

```powershell
cd "$HOME\Documents\nexus-scholar-harness-demo"
$env:NEXUS_ALLOW_NETWORK='0'
$env:NEXUS_RECORD_CASSETTES='0'
$env:PYTHONDONTWRITEBYTECODE='1'
$env:NEXUS_REWRITE_PYTEST_LIB="$HOME\Documents\nexus-scholar-harness\.venv\Lib\site-packages"
$entry='import os, sys; sys.path.append(os.environ["NEXUS_REWRITE_PYTEST_LIB"]); import pytest; raise SystemExit(pytest.main(sys.argv[1:]))'
.\.venv\Scripts\python.exe -c $entry -o addopts='' -q -p no:cacheprovider tests/inception tests/authority tests/console/test_inception_api.py tests/console/test_workspaces_api.py tests/test_protocol_identity_conformance.py tests/test_contract_artifact_chain.py tests/mcp tests/recon
.\.venv\Scripts\python.exe -c $entry -o addopts='' -q -p no:cacheprovider tests/kits/search tests/kits/graph/test_builder.py tests/kits/graph/test_graph_export.py tests/kits/pdf/test_validator.py tests/unit/test_claim_citation_contract.py tests/unit/test_effective_method.py tests/unit/test_graph_stage.py tests/unit/test_matrix_stage.py tests/console/test_export_api.py
```

These checks establish a baseline, not full system equivalence. Before any production switch, capture the agreed test cases and fixture digests under a pinned dependency setup, finish recovery/durability gates, and run a cold offline installation with neither Python nor a web account.

## Phase 3 fixture walkthrough · 2026-12-11

- **Scope:** the focused Python revisit before Phase 3 corpus/screening design, at the same pinned revision `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d` in `nexus-scholar-harness-demo`. No Python source was edited; the walkthrough ran in a disposable temp workspace.
- **Python execution:** `uv run --extra dev pytest tests/cli/test_accept_corpus.py tests/test_screening_events.py tests/kits/search/test_dedup.py tests/kits/search/test_dedup_scoring.py tests/kits/search/test_dedup_parameters.py tests/kits/search/test_dedup_tiers.py -q` → **119 passed**. Dual-screening subset (`tests/test_screening_decision_integrity.py -k "dual or adjudicat or con10 or con14"`) → **7 passed**.
- **Walkthrough evidence:** staging PubMed NBIB (3) + IEEE RIS (4, stray line 1 + `PY - in press`) produced diagnostics `IMPORT_BAD_TAG`@1 and `IMPORT_BAD_YEAR`@22 with all 7 records kept; acceptance reported "5 studies from 7 records", a retry left exactly one snapshot, and late staging was refused `CORPUS_ALREADY_ACCEPTED`. Screening-intake replay then matched the fixture steps: replay=`duplicate`, same-ID outcome change=`IDEMPOTENCY_CONFLICT`, a second reviewer's contrary vote `accepted` as an independent head (per-reviewer conflicts only), supersede-to-reopen accepted with parent linkage, 5 events stored.
- **Output:** [`tests/fixtures/screening/phase3-acceptance.json`](../../tests/fixtures/screening/phase3-acceptance.json) is the one shared acceptance fixture (inputs, expected import/dedup/acceptance/batch outcomes, 9 screening steps, dual adjudication cases, final projection, intentional Go differences). Its source texts were re-staged through the Python oracle after writing and matched records/diagnostics exactly.
- **Go execution:** `TestPhase3AcceptanceFixtureReconciles` passes (fixture-internal consistency gate). The Go corpus/screening engine does not exist yet, so no Go behavior parity is claimed by this slice.
