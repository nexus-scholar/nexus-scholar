# Deployment proposal · Desktop local-first + Web multi-user + sync

**Status:** Proposed (2026-12-13). Not scheduled; recorded so the architecture seams are preserved while the single-device app ships.

## Decision summary

Run **one Go binary in two modes** (`NEXUS_MODE=local|server`):

1. **Desktop (local-first, installable):** today's model — loopback server, browser or embedded WebView, per-user data root, no account.
2. **Web (hosted, multi-user):** the same binary + frontend behind HTTPS on one node, with real accounts (OAuth/OIDC) and workspace memberships. Collaboration is safe via existing revision CAS; realtime presence is optional later.
3. **Sync (server-authoritative):** desktop caches locally and syncs through the server, which owns audit sequencing. Append-only data (screening votes, corpus sources, assistance decisions) merges offline; drafts remain CAS-guarded; confirmed protocols are server-sequenced.
4. **Account linking:** desktop connects to the web account via OAuth device-code flow (or loopback redirect); refresh tokens live in the OS credential store; linking never rewrites historical audit actors.

## Why this fits the current codebase

| Current seam | How deployment modes reuse it |
| --- | --- |
| `bootstrap.ResearchOptions(boundary, store)` parameterizes app by security boundary + store | Mode flag selects local boundary vs server boundary; handlers unchanged |
| `localauth.Boundary` (loopback, launcher secret, catalog actor) behind `Security` interface in handlers | Server boundary implements the same interface with session user / OAuth identity |
| Every store operation takes a server-derived `actor`; catalog checks ownership | Server mode: actor = authenticated user; catalog adds memberships (owner/editor/viewer) instead of owner-only checks |
| Draft revision CAS → 409 stale | Multi-user editing without lost updates; offline draft conflicts surface through existing stale UI |
| Immutable screening/corpus/assistance events with idempotency keys + receipts | Sync outbox payloads already carry exactly-once semantics |
| Backup/restore ZIP with verified audit snapshot + ownership-recovery event | Migration path today; linking model tomorrow (record grant separately, never rewrite history) |
| Settings screen (installation-local, masked keys, env fallback) | Natural home for "Connect Nexus account" + token status |

## Known blockers / required changes

1. **Audit sequence fork:** per-workspace `sequence` + `previous_hash` assume a single writer. Sync requires the server to stamp sequence/hash on push (central sequencer); clients keep a pending outbox with temporary ids.
2. **Per-process `APP_KEY` + in-memory sessions** (`bootstrap/research.go`): server mode needs a stable env key and a database-backed session driver.
3. **Catalog schema:** add `users`, `workspace_memberships`, `linked_accounts` (provider, subject, user_id, device actor, linked_at). `actor_kind` in audit envelopes gains `user` alongside `local`.
4. **Packaging:** embed built frontend assets (`go:embed`), installer (Inno/NSIS), code signing, optional WebView shell and signed auto-update. No packaging exists for the Go app today.
5. **Sync API surface:** new authenticated (`Bearer`, scope-limited) endpoints distinct from browser cookies: push outbox, pull events since cursor, per-workspace sync state. Outbox tables live in the catalog.

## OAuth connection design (desktop → web account)

- Prefer **device-code flow**: desktop displays a code, user approves in browser; no fixed callback port, works headless.
- Alternative: loopback redirect `http://127.0.0.1:<port>/oauth/callback` (RFC 8252 native-app pattern — the launcher exchange already uses the same loopback trust muscle).
- Providers: self-hosted accounts (framework session auth) plus OIDC (Google/GitHub/Microsoft/university SSO).
- Refresh token in OS credential store (Windows Credential Manager/DPAPI), access token in memory only. Tokens never enter workspace DBs, backups, or audit payloads.

## Phased path

1. **Desktop installer** (embed assets, installer, browser-or-WebView shell, per-user data root). Ship single-user.
2. **Server mode** behind `NEXUS_MODE=server`: accounts + OAuth sign-in, memberships, stable key/sessions, single-node deployment with persistent volume.
3. **Linking + Tier-1 sync:** device flow, server-sequenced push/pull for shared workspaces; private workspaces remain local-only until linked.
4. **Optional realtime:** presence/notifications over framework channels; simultaneous draft editing stays CAS-based unless product demand justifies CRDT (not planned).

## Explicit non-goals

- Peer-to-peer sync (conflicts with hash-chain audit design).
- Offline *confirmed-protocol* creation on two replicas (protocol confirmation is server-sequenced by design).
- Multi-node server scaling before single-node proves out (per-workspace SQLite files assume one process).
