# Discovery UI specification · Find studies

**Status:** Draft (2026-12-13). Design only; discovery is deferred in the first-release scope.
**Contract source:** the `providers-search-discovery` worktree (read-only inspection, 2026-12-13):
`routes/research.go`, `handlers/researchworkspaces/discovery.go`, `internal/workspace/discovery.go`,
`internal/discovery/{discovery,engine,registry}.go`, `tests/feature/research_discovery_http_test.go`.
If the backend contract changes, this specification follows the contract.

## Purpose

The **Find studies** stage turns an approved protocol into a set of bibliographic records, and hands
them to Corpus. It is the step between "the plan is approved" and "these records are the corpus".

Three rules shape every screen:

1. **Approval is not execution.** Before a run, the UI says *Planned, not run* - never "searched".
2. **The server owns numbers.** Counts, caps, totals and status all come from responses. The client
   never estimates, sums provider totals or invents a result count.
3. **A run is provisional until the corpus accepts it.** Run counts are labelled provisional;
   only an accepted corpus snapshot is authority.

## Journey placement

```
Inception -> Protocol -> [ Find studies ] -> Corpus -> Screening
```

- **Entry gate:** a confirmed protocol (`receipt.review_id`). Scope is `{kind:"review", id:<review>}`
  and the query is derived from the approved search strategy.
- **Exit:** the run's records become corpus sources (handoff, not yet in the backend contract).
- **Re-entry:** the run history for the scope lets a researcher reopen any past run after a reload.

A draft can be searched too (`scope.kind = "draft"` with purpose `exploratory` or `recall`), but
`harvest` requires a confirmed review. The Find stage after approval always uses the review scope.

## Backend contract (observed)

Base: `/api/v1/research/workspaces/{workspace}/discovery`.

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| GET | `/providers` | - | `{items: Descriptor[], live: boolean}` |
| POST | `/plans` | `DiscoveryOptions` | `DiscoveryPlanView` |
| POST | `/runs` | `DiscoveryOptions` + required `Idempotency-Key` | 202 `DiscoveryRun`; replay 200 + `X-Idempotency-Replayed: true` |
| POST | `/runs/{run}/cancellations` | - | running view, then `cancelled`; finished run 409 `RUN_NOT_RUNNING` |
| GET | `/runs?scope_id=` | - | `DiscoveryRun[]` |
| GET | `/runs/{run}` | - | `DiscoveryRun`; `?records=0` omits records |
| GET | `/runs/{run}/records?offset=&limit=` | - | paged records (`limit` 1-500, total returned) |

Corpus handoff (outside the discovery prefix):
`POST /api/v1/research/workspaces/{workspace}/reviews/{review}/corpus/discovery-runs`
with `{"discovery_run_id": "DRN-…", "label": "Harvest"}` and an `Idempotency-Key`.

`DiscoveryOptions`:

```jsonc
{
  "scope": { "kind": "review", "id": "REV-..." },   // or "draft"
  "purpose": "harvest",                               // harvest | exploratory | recall
  "providers": ["openalex", "crossref"],              // empty = all available
  "query": { "concepts": [{ "terms": ["..."], "operator": "OR" }],
             "from_year": 2015, "to_year": null,
             "languages": ["en"], "open_access": false },  // omit to derive from the scope
  "limit": 500, "page_size": 100
}
```

Key facts the UI depends on:

- The server resolves the scope digest; a client-supplied digest is never trusted.
- Omitting `query` derives it from the scope's structured search strategy (`derived: true`).
- `harvest` on a draft is refused with a field error; a confirmed draft must use the review scope.
- `Plan` = `{purpose, query, query_text, legs[], warnings[], digest}`.
- `LegResult` = `{provider, status, cap, cap_source, page_size, fetched, reported_total?, translated,
  notes?, error?, started_at, finished_at}`.
- `DiscoveryRun` = `{id, scope, scope_digest, purpose, status, plan, legs, records?, record_count,
  duplicate_count, error?, created_at, finished_at?}`.
- Run status: `running`, `succeeded`, `failed`, `cancelled`, and derived `interrupted` (process died).
  Leg status adds `failed` and `cancelled`.
- Runs execute asynchronously on their own context: the request context no longer kills a run.
  `Idempotency-Key` is required; replaying a finished run returns 200 with
  `X-Idempotency-Replayed: true` and `replayed: true` in the body. An active run under the same key
  is `ErrDiscoveryRunActive`. `Store.Close` cancels in-flight runs and waits for them.
- `Descriptor` = `{key, label, version, available, disabled_reason?, purposes[], credential,
  capabilities{search, boolean_operators, fielded_search, year_range, language_filter,
  open_access_filter, cursor_paging, resolve_by_doi, max_page_size, max_records}}`.
- Protocol `target_databases` are intersected with registered providers. Unconfigured databases
  become plan warnings ("target database semanticscholar is not configured; it was not searched")
  and the request only fails when none are configured.
- The protocol's open-access *preference* is not a filter: it produces a plan warning. Only an
  explicit `query.open_access` filters.
- Credentials come from installation Settings: the OpenAlex key via `ResolveAPIKey("openalex")` and
  the contact email via `Store.ContactEmail` (with a `SCHOLAR_MAILTO` fallback). Discovery itself is
  behind a `NEXUS_DISCOVERY` opt-in.
- `GetDiscoveryRun` returns at most 2000 records with `records_truncated: true`; `record_count`
  remains authoritative.
- Runs carry a `data_digest` over legs + records, included in the audit payload and recomputed on
  read; tampered records surface as `ErrUnavailable`. List responses do not verify it (they do not
  load records).
- Query limits mirror Inception: 25 concepts, 25 terms per concept, 500 runes per term. Reserved
  provider punctuation is sanitized at translation time with a leg note.
- The corpus handoff requires a review-scoped run that matches the review's confirmed protocol
  fingerprint, has status succeeded or partial, and contains records. Records are converted to RIS
  and pass through the normal corpus staging parser, so preview, dedup and acceptance are unchanged.
  Schema v8 adds `corpus_sources.discovery_run_id`; the run's `data_digest` is verified before
  staging and the run ID is in the audit payload and staged-source response. `AcceptCorpus` remains
  the only gate that creates a snapshot.
- `providers` reports `live`. When `NEXUS_DISCOVERY` is off, `live` is false and each descriptor
  carries its `disabled_reason`.
- Live provider coverage is OpenAlex, Crossref, Semantic Scholar, arXiv, PubMed and bioRxiv.
  Semantic Scholar can use an API key; arXiv, PubMed and bioRxiv are keyless. bioRxiv has no text
  search, so it is a bounded local-filter adapter that is registered but left out of implicit
  plans (it must be selected explicitly). Each provider has its own request budget.

## Screen map

One view, `view = 'discovery'`, added to the Research shell between Protocol and Corpus.

```
gated ──(protocol approved)──▶ setup
setup ──"Preview plan"──▶ planning ──▶ planReady | planFailed
setup ──"Run search"────▶ starting ──▶ running
planReady ──"Run search"────────────▶ starting
running ──poll──▶ running | succeeded | failed | interrupted | cancelled
succeeded ──(handoff available)─────▶ corpus
history ──select run──▶ run detail (any terminal state)
```

State lives in one hook, `useDiscovery`, keyed by workspace + review:
`providers`, `form`, `plan`, `run`, `runs`, `busy`, `error`, `fieldErrors`.

## Layout

Main column, stacked cards (shadcn `Card`):

1. **Header** - serif `Find studies` title, scope line (`Review title · protocol <fingerprint[0..12]>`),
   a status `Badge` (`Planned, not run` / `Running` / `Succeeded` / `Failed` / `Interrupted` /
   `Cancelled`), and the history count.
2. **Search setup** - providers, query, limits, actions.
3. **Plan preview** - shown after a plan; replaced by the run card while a run exists.
4. **Run** - progress, legs, counters, records preview, actions.
5. **Previous runs** - a table; selecting a row loads it into the run card.

Components: `Card`, `Field`/`FieldGroup`/`FieldSet`, `Checkbox`, `Select`, `Input`, `Badge`,
`Alert`, `Table`, `Skeleton`, `Spinner`, `Empty`, `Tooltip`, `Button`.

## State specifications

### 1. Gated

Shown when there is no confirmed protocol.

- `Alert`: "Find studies needs an approved protocol. Approval fixes the search plan this stage runs."
- `Button` **Go to Protocol**.
- No provider or query controls rendered.

### 2. Setup

**Providers** (`FieldSet` "Providers", from `GET /providers`):

- One row per provider: `Checkbox` + label + version `Badge` + capability summary
  (e.g. "year filter · DOI lookup").
- `available: false` disables the checkbox and shows `disabled_reason` inline. Link to Settings only
  when the reason actually names a credential: today both providers report
  `credential: not_required` and the only reason is the `NEXUS_DISCOVERY` opt-in, so show that
  reason plainly instead. Never hide an unavailable provider.
- Select all available by default; remember the selection for the session (not across devices).

**Query** (`FieldGroup`):

- Derived mode: a read-only summary of concepts, years, languages and OA flag, with a
  `Badge variant="outline"` **From approved protocol** and a **Edit query** button.
- Edited mode: concepts (terms as one-per-line `Textarea` or a term list, per-concept `Select`
  operator OR/AND), from/to year (`Input type=number`), languages (one per line), OA `Checkbox`,
  `limit` and `page_size` inputs. **Reset to protocol** restores derived mode.
- `purpose` is not a free choice in this stage: `harvest` for review scope. Show it as text, not a
  select. (Draft exploratory/recall belongs to a later recon surface.)

**Actions:**

- `Button variant="outline"` **Preview plan** (always enabled when the form is valid).
- `Button` **Run search** - disabled until a fresh plan exists for the current form; tooltip
  "Preview the plan first" when disabled.

### 3. Planning / plan preview

While `POST /plans` is in flight: `Skeleton` rows and a disabled `Button` with `Spinner`.

On success (`DiscoveryPlanView`):

- **Plan summary**: `query_text` in a mono block, `digest` short in `text-muted-foreground`.
- **Legs table**: provider, planned cap, cap source, notes. A provider whose capabilities drop part
  of the query is called out ("Crossref ignores the language filter").
- **Warnings** (`view.warnings[]` - note that `plan.warnings` exists but is currently never populated
  by the backend) as `Alert`s - never hidden.
- Actions: **Back to query** (`outline`), **Run search** (`default`).

On failure: `Alert variant="destructive"` with the server `code` + `message`; field errors render
under the matching `Field` with `data-invalid`/`aria-invalid`; the form keeps every value.

### 4. Starting / running

- `POST /runs` in flight: disable the button, show `Spinner`, keep the plan visible.
- `running`: run card with a `role="status"` line "Searching N providers…", a live per-leg table
  (provider, `Badge` status, fetched, reported total or "not reported", notes/error) and counters:
  **fetched** (`record_count`) and **duplicates removed** (`duplicate_count`).
- Note: "You can leave this screen - the search keeps running on this device." (The run is
  server-side; the history reopens it.)
- **Cancel** posts to `/runs/{run}/cancellations` while the run is `running`. Cancellation persists
  partial legs and records and writes the audit event on a detached context; polling then shows
  `cancelled`. A finished run is refused with 409 `RUN_NOT_RUNNING`.
- Poll `GET /runs/{run}?records=0` every 1.5 s while `running` (summary only - never re-download the
  embedded records on each poll); stop on any terminal status, then fetch records once; pause while
  the document is hidden and refetch on focus; never overlap requests; on repeated failures back off
  (2 s, 4 s, 8 s, max 15 s) and after 5 failures show a manual **Retry** instead of polling.

### 5. Succeeded

- Summary sentence: "Found {record_count} records across {legs with fetched>0} providers ·
  {duplicate_count} duplicates marked · {record_count - duplicate_count} unique after dedup
  (derived)". `record_count` includes duplicates, so the unique number is derived and labelled as
  such - never presented as a server field.
- Legs table as above, with provider-reported totals labelled as reported, not authoritative.
- Records preview: `Table` of the first 10 records (title, year, provider, DOI); footer
  "Showing 10 of N" with **View all records** opening the paged `GET /runs/{run}/records` table. When
  `records_truncated: true`, say "Showing the first 2000 of N records" and keep N from
  `record_count`.
- Actions:
  - **Send to Corpus** - primary; posts the handoff with a required label and `Idempotency-Key`.
    Enabled only for a review-scoped run with records and status succeeded/partial; disabled with
    the server reason for draft-scoped, cancelled, failed or interrupted runs.
  - **Run again** (outline) - starts a new run with the same options and a new key.
  - **Export run IDs**? No - out of scope.

### 6. Failed / interrupted / cancelled

- `Alert variant="destructive"` with the run error and per-leg errors in the table.
- `interrupted`: "The app stopped before this run finished. The partial results below are kept."
- Actions: **Retry** (new run, same options), **Back to setup**, and for interrupted runs
  **View partial results** (records already fetched, if the API returns them).
- Never present a partial run as complete.

### 7. History

`GET /runs?scope_id=`:

- `Table`: started, purpose, providers, status `Badge`, found, duplicates, duration.
- Empty state (`Empty`): "No searches yet for this protocol."
- Row click loads that run into the run card (records re-fetched if needed).
- History reloads after every terminal state and on mount.

## Copy rules

| Situation | Wording |
| --- | --- |
| Before any run | **Planned, not run** |
| Running counts | **Fetched so far**, never a final total |
| Provider total | **Reported total** (may be absent) |
| After a run, before corpus | **Provisional results** |
| After corpus acceptance | **Accepted corpus** |
| Dedup | **Duplicates removed**, not "deduplicated N to M" unless both numbers are server values |
| No providers available | "No discovery provider is configured. Add a key in Settings." |
| Derivation | **From approved protocol** |

Never write a count the server did not return. Never round a count. Use `toLocaleString` for display
only.

## Error and edge states

| Case | Behavior |
| --- | --- |
| 401/403 boundary | The shell's launch flow handles it; the panel shows nothing special. |
| 404 workspace/run | `Alert`: "This run is no longer available." Back to history. |
| 409 active run under the key | The same key normally replays the run; a 409 (`DISCOVERY_RUN_ACTIVE`) is a rare insert race - list the scope's runs and reopen the active one. |
| 409 `RUN_NOT_RUNNING` on cancel | The run finished first; refresh it and hide Cancel. |
| Handoff refused (409/422) | Show the server code and message; keep the run selected. |
| 422 field error | Inline under the field; keep values; focus the first invalid field. |
| 503 storage unavailable | `Alert` with retry, no form reset. |
| Tampered run (`ErrUnavailable`) | "This run could not be verified" - treat as unavailable, never show its records as trusted. |
| Provider leg failed | Leg row shows the provider error; the run may still succeed partially. Say so. |
| Run with zero records | "No records matched. Widen the query or providers and run again." |
| Records omitted | If `records` is absent, show "Records are not loaded for this run" + **Load records** (paged endpoint). |
| Huge run | Records render paged; never render all records at once. |

## Accessibility and responsive behavior

- The run status line is `role="status"`; errors use `aria-live="assertive"` through `Alert`.
- Focus moves to the card title when a state replaces another (plan -> run, run -> finished).
- Tables have captions and header scopes; the legs table summarizes status in text, not color alone.
- Disabled actions state the reason in visible text (or an adjacent hint), not only a tooltip.
- One column on narrow screens: provider rows stack, tables scroll horizontally, counters wrap.

## Client seam (implementation plan)

| File | Responsibility |
| --- | --- |
| `resources/js/research/api.ts` | Types (`DiscoveryProvider`, `DiscoveryOptions`, `DiscoveryPlan`, `DiscoveryRun`, `DiscoveryLeg`) and calls `listDiscoveryProviders`, `planDiscovery`, `startDiscovery`, `listDiscoveryRuns`, `getDiscoveryRun`. Reuse `request()` and `Idempotency-Key` retention. |
| `resources/js/research/useDiscovery.ts` | Form state, derived/edited query, plan, run, polling lifecycle, history, error mapping. |
| `resources/js/research/DiscoveryPanel.tsx` | Rendering only; receives the hook state as props (same pattern as the other panels). |
| `resources/js/pages/Research.tsx` | `View` gains `'discovery'`; tab **Find** between Protocol and Corpus, gated on `reviewId`. |
| `resources/js/research/ResearchFrame.tsx` | Tab entry and icon. |

Build order: presentational panel against fixture data -> hook and `api.ts` -> wire to the real
endpoints after the backend merges.

**State location:** the panel stays mounted while a workspace and review are open (the
`CorpusWorkflow` pattern: rendered once, hidden by `view`), so a running poll survives tab switches
without lifting state into `Research.tsx`. On mount the hook lists the scope's runs and automatically
reopens a `running` (or `interrupted`) run, which also covers reloads and leaving the review.

**`DiscoveryPanel` props:** `{workspace, reviewId, title, fingerprint?, view, disabled, onView}`.
`onView` lets the panel move to Corpus after a handoff and to Settings from provider reasons.

## Open dependencies for the backend session

Resolved by the 2026-12-13 backend pass: the cancel endpoint, the corpus handoff, the required
`Idempotency-Key` and replay header, records paging (`offset`/`limit`, `records=0`), provider
credentials from Settings, and the `live` opt-in flag.

Open:

1. **Progress**: polling is the v1 mechanism; an SSE stream is an optional later replacement behind the same hook.
2. **Defaults**: server defaults for `limit`, `page_size`, provider selection and run retention.
3. **Scope values**: confirm that `scope.id` for a review is the review ID from the approval receipt and that history filters by it.
4. **Handoff refusal codes**: the UI renders code + message; enumerate them once the backend documents them.

## Out of scope

Reconnaissance, citation chasing, lawful acquisition, PDF retrieval, extraction, and screening.
Discovery stops at a provisional record set; everything downstream keeps its existing flow.

## Acceptance scenarios (for a later browser harness)

1. Without a protocol, the stage is gated and renders no run controls.
2. With an approved protocol, the plan is derived and marked **From approved protocol**.
3. Editing the query sends an explicit query; resetting restores derivation.
4. An unavailable provider is visible, disabled, and links to Settings.
5. Starting a run twice with the same key returns the same run.
6. A running run survives a page reload and is reopened from history.
7. A failed leg is visible without turning a partial run into a success.
8. No screen ever shows a count that is absent from the server response.
9. Cancel on a running run ends as `cancelled` with partial legs kept.
10. The handoff stages the run's records and Corpus preview shows them; acceptance stays a separate step.
11. Records page beyond the embedded preview without loading the whole run.
