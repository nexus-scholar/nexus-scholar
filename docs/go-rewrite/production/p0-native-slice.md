# P0 native Systematic slice: implementation notes

Executable slice behind `internal/inception.CompileNative` (`nexus-native-protocol-v1`).
The legacy Python-compatible `Compile` path and its four goldens are unchanged;
the preview endpoint now serves the native profile through `CompileDraftSnapshot`.
Raw native drafts use `DecodeNative`; `Decode` remains the legacy decoder and
rejects native-only members even when their values are null or empty.

## Format

- Canonical `search_strategy` replaces legacy `languages` with `language_scope`
  at the same position. Field order is `mode`, then `languages` (restricted only).
- Explicit unrestricted encodes exactly as `{"mode":"unrestricted"}`.
- Draft states: `language_scope` absent (with legacy `languages` also absent)
  resolves through the pinned template with origin `template`; an explicit
  native scope (or a lone legacy `languages` list) resolves with origin
  `researcher`. Setting both representations is refused.
- Preview (`NativePreview`) is transport-neutral: encoding profile,
  fingerprint, effective language scope with origin and label, structured
  search plan with deterministic query summary, source-to-canonical question
  references, and status `Planned, not run`. Status is outside the canonical
  protocol bytes; no executed-search evidence is produced.
- Search plan: concepts, synonyms and operators are preserved in draft order.
  The query summary joins each concept's terms with its operator (terms
  containing whitespace are quoted; multi-term groups are parenthesized) and
  joins concepts with `AND`. It is a rendering of the plan, not a stored
  database query. The draft field `query_text` is refused outright; the legacy
  compiler likewise refuses native-only fields (`language_scope`, `row_id`,
  `query_text`) instead of silently ignoring them.
- Questions carry stable `row_id`s in native drafts. Criteria `maps_to_rqs`
  holds source row IDs and is translated to `RQ1…RQn` by the previewed
  revision's order before encoding. Duplicate row IDs, missing row IDs and
  dangling links are refused. `question_references` returns source and
  projected IDs.

## Decisions where the contract was open

- Language vocabulary: the P0 docs reference a validated vocabulary without
  enumerating it. This slice validates code shape only (BCP 47-style subtags),
  with normalization: trim whitespace, `_` → `-`, primary subtag lower-cased,
  script title-cased, region upper-cased, variants lower-cased. No ISO 639
  allowlist is applied yet.
- Duplicates after normalization are removed and the restricted list is sorted
  ascending, giving a deterministic, duplicate-free list. Modes are exact
  tokens (`unrestricted`/`restricted`); anything else is refused.
- Unrestricted refuses any present `languages` field, including an explicit
  empty list; restricted requires a nonempty list.
- All three pinned v1 templates default to English-only restricted scope
  (matching the legacy default). A template with no language rule fails
  readiness with a `language_scope` field error (covered at resolver level,
  since built-in templates all define a rule).
- Origin strings are `researcher` and `template`. Labels: unrestricted →
  `No language restriction`; template-default English-only →
  `English only · Template default`; other restricted scopes list their codes.

## Fixtures

- `testdata/native-unrestricted|native-restricted|native-template-default`
  (intent + canonical protocol + SHA-256): synthetic UAV multispectral
  weed-segmentation Systematic drafts with a structured term edit, two
  questions and a criterion linked by row ID.
- `testdata/native-preview-acceptance.json`: concrete input and expected
  preview for later React integration, including `No language restriction`,
  the effective term edit and `Planned, not run`.

## Deferred to P3/P5 (durable drafts)

The current chat prototype saves to browser-local storage; that is demo
behavior and proves nothing below. With durable SQLite drafts (P3) and the
manual UI (P5), assert in the browser: save, restart and resume shows the same
row IDs, order and unresolved scope; reordering questions in the UI and
re-previewing keeps each criterion attached to its original question; stale
saves from a second tab conflict without overwriting; the preview shows the
effective language label and origin, the edited term in the query summary,
`Planned, not run`, and the fingerprint that matches stored bytes on
read-back; confirmation happens once even with retries. Assisted lock and
proposal behavior remains P4 + P5.
