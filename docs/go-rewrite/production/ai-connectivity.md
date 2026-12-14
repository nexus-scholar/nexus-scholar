# AI connectivity and surface map

Status: research record. Written 2026-12-14 against `a6cafa2` (workspace schema v11).
Purpose: record what the AI surface is today, what the docs intend, and every viable way
to connect model access to the app - so the gateway work starts from facts instead of
memory. This complements `review-desk-ai.md` (the target design) and
`ai-inception-milestones.md` (the M0-M4 record).

## Part 1 - Current AI surface

### What exists

One AI feature ships: Inception "Draft with AI" assistance.

- Contract (`internal/inception/proposals.go`): contract v1, Systematic `PRISMA_SLR` v1 only.
  A request carries draft ID, base revision, brief (<=8000 runes), selected and locked
  fields, verified evidence IDs and question row IDs. Provider output is a versioned JSON
  envelope (`contract_version`, `clarifications`, `warnings`, `proposals`). Proposals are
  typed allowlisted operations (11 ops: `set_title`, `set_question`, `add_question`,
  set/add inclusion and exclusion criteria, `add_concept`, `replace_concept`,
  `add_concept_term`, `set_language_scope`) with a stable target ref, exactly one typed
  value, rationale, assumptions and evidence IDs. Arbitrary JSON Patch is rejected.
- Server validation: strict decode (unknown fields refused), bounds, operation and target
  allowlists, selected-field check, typed value validation, criterion-question link checks,
  unsupported-claim scan, evidence-subset check, lock blocking (blocked proposals are kept
  but inapplicable), server-assigned proposal IDs, server-derived materiality.
- Apply core `ApplyDecisions`: re-derives materiality, rechecks eligibility and locks,
  revalidates values, rejects contradictory decisions, validates the resulting intent.
- Provider seam (`internal/assistance/provider.go`):
  `Name() string; Model() string; PromptVersion() string; Generate(ctx, req) ([]byte, error)`.
  The only implementation is `Fake` (modes normal/malformed/mixed/oversized/error, optional
  gate channel, verbatim override). Production defaults to the fake, so the shipped
  "Draft with AI" button never reaches a real model.
- Run lifecycle and persistence (`internal/workspace/assistance.go`, schema in
  `drafts.go`): `assistance_runs`, `assistance_proposals`, `assistance_decisions`,
  `assistance_requests` (idempotency receipts). One active run per draft, in-process
  goroutine with cancellable context, output size-capped before decode, conditional status
  transition that discards late output after cancellation, one transaction for
  decisions + new revision + audit + receipt.
- HTTP (`handlers/researchworkspaces/assistance.go`): `POST/GET .../assistance-runs`,
  `GET .../{run}`, `POST .../{run}/cancellations`, `POST .../{run}/decisions`,
  `POST .../assistance-runs/import` (paste model output; 512 KiB).
- Frontend: `resources/js/research/AssistancePanel.tsx` (inline state, no hook file),
  800 ms polling capped at 40 attempts, localStorage retention of the apply request and
  key, client-side copy-prompt builder, proposal cards with accept/edit/dismiss.
  `resources/js/pages/InceptionChat.tsx` is a browser-only prototype.
- Limits: 20 proposals, 5 clarifications, 10 warnings, 5 assumptions, 50 request evidence
  IDs (10 per proposal), 64 question row IDs, 20 concept synonyms, 2000-rune text,
  500-rune term, 512 KiB output, 200-byte idempotency key.
- Settings (`internal/workspace/settings.go`): `llm.{openai_compatible,anthropic,gemini}`
  profiles with `base_url`, `model`, `api_key` and env fallbacks `OPENAI_API_KEY`,
  `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`. HTTP only exposes `KeyStatus{configured, source}`.
  No code consumes these LLM settings.

### What the docs intend

`review-desk-ai.md` specifies: an asynchronous application service with one configured
local-model adapter plus the in-process fake (remote adapter deferred); revision-bound
bounded context; typed allowlisted output with server IDs; queued/running/succeeded/
failed/cancelled with stale late results non-applicable; accept / accept-with-edit /
reject decisions applied atomically; size/duration/concurrency/retry limits; assistance
off by default, destination and exact outgoing scope shown, minimum fields sent, no raw
prompts or responses retained by default, mandatory budgets.

`ai-inception-milestones.md` records M0-M4: M1 fake workflow, M2 UI, M3 copy-prompt/import
(superseding the loopback adapter), M4 usability check. M4 verdict: exit evidence met on
two unseen briefs, but benefit NOT demonstrated; it recommends a scope revision (the copy
prompt advertises `set_title`/`add_question` that the server drops, and dropped issues are
not shown in the panel).

Invariants across the docs: AI proposes, the researcher decides, the server validates and
persists. AI never gets credentials, tools, filesystem access or approval authority.
Pending, rejected, blocked, stale or cancelled proposals never enter effective protocol
bytes. Materiality is server-derived. No silent mutation; locks cannot be bypassed.
Assistance never writes `field_origins`. Manual drafting, preview, screening, publication,
backup and export must work with AI disabled. Screening AI is advisory only - a model can
never be the approval author. Evidence contracts: typed outputs, validated citations.
Other specs name driver contracts, prompt digests, task versions, usage and price
versions (module 06), extraction outputs and embeddings (module 04), grounded synthesis
with extractive fallback (module 05), and screening proposals with calibration and a
prompt gate (module 02).

### Insertion points by module

Named by the docs:

- Inception: the only shipped surface; improvement/gap modes and a real adapter deferred.
- Protocol: typed term/operator edits only; AI has no role in preview or confirmation.
- Recon: "keyword or semantic mode"; semantic reconnaissance needs its own adapter and
  evidence contract. Go recon is keyword-only today.
- Screening: model proposals, calibration, prompt gate, agent runs, proposal inbox,
  quarantine. Go screening is fully manual and blind.
- Corpus: extraction suggestions, embeddings, retrieval/rerank.
- Reporting/synthesis: grounded synthesis with optional LLM callable (module absent in Go).
- Settings: "workspace AI policy and configured local model".

Only implied: discovery query expansion, recon LLM direction generation, acquisition OCR.

### Provider abstraction state

The interface is provider-independent but skeletal: no registry, HTTP client, prompt
renderer, usage/cost fields, streaming, retry taxonomy or adapter. Nothing is wired.
A clean boundary needs: an adapter reading base URL, model and key through
`Store.ResolveAPIKey` (stored-first, env fallback), injected at bootstrap; server-side
prompt construction and versioning; bounded HTTP transport with timeouts, cancellation,
redacted errors and transient/auth/quota/schema/config classification; response
translation into the contract envelope with usage metadata; no raw prompt/response
retention; provider selection policy; a pure, testable parse/translate layer.

### Oracle delta

The Python oracle (`nexus-scholar-harness-demo`, revision `a0191cc6`) has a full
screening-AI stack Go has not ported: `scholar_agent/drivers/*` (one Driver protocol,
structured-output negotiation, statuses ok/refusal/truncated/invalid/error, per-provider
parsing), a versioned screening task with prompt hash and JSON schema, prompt gate,
calibration, proposal engine, agent runs and MCP tools - plus grounded synthesis,
extraction prompts and embeddings. Go has what the oracle lacks: the whole native
Inception assistance run/proposal/decision/import pipeline.

### Test patterns to follow

- Store-level (`assistance_test.go`): inject the fake via `store.SetAssistanceProvider`,
  use its modes and a gate channel for cancellation/late output, assert revisions,
  decision/audit/receipt rows, replay, rollback, locks, stale revisions.
- Feature/HTTP (`research_assistance_http_test.go`): real sessions, idempotency keys,
  poll to terminal status, assert problem codes.
- Contract goldens (`proposals_test.go` + fixtures).
- For a future HTTP adapter: pure translation functions over recorded provider bodies,
  plus an `httptest` server for transport behavior. There is no AI `httptest` yet because
  no adapter exists.

### Known inconsistencies

- Settings exposes LLM profiles while the AI design says no endpoint or credential is
  configured; the storage exists but nothing reads it.
- Docs say `ai-runs`/`proposal-decisions`/`provider-tests`; the code ships
  `assistance-runs`/`decisions` and no provider-test route.
- M4 prompt/server mismatches (`set_title` advertised but not selected by default;
  `add_question` always rejected; dropped proposals not surfaced).

## Part 2 - Connectivity routes

### Three credential families

| Family | What it is | Usable by the app? |
| --- | --- | --- |
| API key / API credits | A real API credential | Yes - the normal path |
| Subscription entitlement | ChatGPT Pro/Business or Claude Max/Ultra/Team plans that grant monthly API credits | Yes, indirectly: credits fund an API key |
| Subscription login (OAuth) | "Sign in with ChatGPT / Claude / Copilot" tokens for the vendor's own agents | No - vendor-bound, rotating, restricted for third-party apps |

### OpenAI-compatible endpoints and direct APIs

Nearly everything speaks the OpenAI wire format, so one adapter shape
(`base_url` + `api_key` + `model`) covers most routes.

| Route | Base URL | Notes |
| --- | --- | --- |
| OpenAI API | `https://api.openai.com/v1` | Paid API credits, separate from ChatGPT |
| Anthropic Claude API | `https://api.anthropic.com` | Messages API, native shape |
| Google Gemini API | `https://generativelanguage.googleapis.com/v1beta/openai/` | Gemini offers an OpenAI-compatible endpoint |
| OpenCode Go | `https://opencode.ai/inference/go` | OpenAI-compatible inference API (`/v1/models`, chat, embeddings, usage). Key = OpenCode personal API key or service-account key; requires a Go/Go Plus/Teams subscription |
| OpenRouter | `https://openrouter.ai/api/v1` | One key, many models; also Anthropic-compatible |
| Groq | `https://api.groq.com/openai/v1` | |
| Together | `https://api.together.xyz/v1` | |
| xAI Grok | `https://api.x.ai/v1` | |
| DeepSeek, Moonshot, Z.ai, MiniMax | native + OpenAI/Anthropic-compatible paths | Hosted in China - privacy setting relevant |
| Mistral, Fireworks, DeepInfra, Cerebras, HF Inference | OpenAI-compatible | Mixed free/paid tiers |
| Vercel AI Gateway, Portkey, LiteLLM, Kong AI Gateway | OpenAI-compatible gateway | Aggregation, budgets, per-team keys |

### Subscription routes (changed repeatedly in 2026)

| Subscription | What it gives | Usable? |
| --- | --- | --- |
| ChatGPT Plus | Nothing for the API | No |
| ChatGPT Pro ($100/$200/$500) | $100/$200/$500 per month in API credits for one linked API org; Business seats $20/$100 pooled, capped $500 | Yes - claim in ChatGPT billing, then use a normal OpenAI API key |
| Claude Pro | No API credits | No |
| Claude Max / Ultra / Team | Monthly API credits (Oct 7, 2026 update) plus subscription limits | Yes - use the API key of the linked Console org |
| OpenCode Go / Go Plus / Teams | $10/$40 subscription with a real inference API | Yes - OpenAI-compatible endpoint above |
| GitHub Copilot | Device-OAuth login for Copilot clients | No - only through entitled clients |
| Google AI Ultra | Pilot sign-in in OpenCode | No general API path |

Vendors keep tightening third-party use of subscription logins. The supported path is the
API key or the granted API credits - never pasting an OAuth token from Claude Code or Codex
into a key field (fragile and a terms-of-service risk).

### Local runtimes

| Runtime | Base URL | Key |
| --- | --- | --- |
| Ollama | `http://127.0.0.1:11434/v1` | Any dummy string |
| LM Studio | `http://127.0.0.1:1234/v1` | Optional |
| vLLM | `http://127.0.0.1:8000/v1` | Optional |
| llama.cpp server | `http://127.0.0.1:8080/v1` | Optional |

This is the only route that keeps research abstracts entirely on the machine.

### Enterprise platforms

| Platform | Auth |
| --- | --- |
| Azure OpenAI / Microsoft Foundry | API key or Microsoft Entra ID; resource name |
| AWS Bedrock | AWS credential chain (profile, SSO, role); region |
| Google Vertex AI | Application Default Credentials + project; or express-mode key |

These need resource/project/region configuration beyond a key field - a later profile
type if institutional deployment happens.

### Agent bridge

The only legitimate way to touch subscription logins is to run a local agent that is
entitled to them (OpenCode, Claude Code) as a subprocess and parse its output. That is not
a completion API: it is slow, agentic and has its own tool loop. Treat it as an optional
later integration, never the primary gateway.

### Mapping onto the existing settings profiles

| Stored profile | Covers |
| --- | --- |
| `openai_compatible` | OpenAI, OpenCode Go, OpenRouter, Groq, Together, xAI, Azure, proxies, Gemini via its OpenAI endpoint, Ollama/LM Studio/vLLM |
| `anthropic` | Claude API and Anthropic-compatible gateways (OpenRouter, DeepSeek, Moonshot, Z.ai, MiniMax, Qwen, Fireworks, local runtimes in Anthropic mode, Claude on Bedrock/Foundry) |
| `gemini` | Optional - redundant with Gemini's OpenAI-compatible endpoint unless native features are wanted |

## Part 3 - Recommendation

1. Build one OpenAI-compatible adapter as the gateway core, plus the Anthropic-native
   Messages adapter, and keep the deterministic fake. Do not build a separate Gemini
   adapter - point Gemini at its OpenAI endpoint.
2. Never store subscription OAuth tokens. Users with ChatGPT Pro, Claude Max or OpenCode
   Go should claim API credits or an API key and paste that.
3. Add auth types later (`azure`, `bedrock`, `vertex`), not now; `api_key` first.
4. Per-profile budgets and privacy disclosure, since aggregators and remote providers
   differ in what they log.
5. Sequence: gateway + real Inception adapter first (the contract already exists), then
   port the oracle's screening suggestion loop (prompt gate, calibration, proposals) with
   blind-safe, advisory-only rules. Recon semantic mode, extraction and synthesis wait
   for their modules.

## Sources

- OpenAI: API credits benefit for ChatGPT subscriptions (help.openai.com, article 20001626).
- Anthropic: Use the Claude Agent SDK with your Claude plan (support.claude.com, article
  15036540, updated 2026-10-30); Monthly API credits for Max, Ultra and Team plans
  (article 17154008).
- OpenCode: Providers (opencode.ai/docs/providers), Go (opencode.ai/docs/console/go).
- Gemini API: OpenAI compatibility (ai.google.dev/gemini-api/docs/openai).
- Provider base URLs: OpenRouter, Groq, Together, xAI, DeepSeek, Moonshot, Z.ai, MiniMax,
  Fireworks, Ollama, LM Studio, vLLM public docs; Azure OpenAI, AWS Bedrock, Google Vertex
  AI docs.
