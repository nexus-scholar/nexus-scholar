# Windows verification, 8 December 2026

The final clean-fixture run used the compiled first-party Laravel Go application, an isolated Python adapter, disk-backed SQLite databases and actual HTTP. An independent Edge check exercised the HTML login and note form. All studies and users were generated fixtures.

| Check | Observed result |
|---|---|
| Toolchain | The official Windows amd64 Go 1.27.5 archive matched its release SHA-256. Go module verification passed. Binary metadata reports go.laravel.com v0.2.0 and modernc.org/sqlite v1.62.0. Go vet and package compilation passed. |
| Database creation | Laravel applied 2 migrations and ran its database seeder. The final HTTP test store contained 2 owners, 2 membership rows and 2 publication receipts. |
| Publication integrity | Invalid HMAC, wrong signing scope, inner/outer workspace mismatch, changed generation fingerprint and changed exact output bytes were refused. Exact replay returned the original receipt. A different valid bundle at the same sequence, a gap and a wrong predecessor were refused. Replaying sequence 1 after sequence 2 left sequence 2 visible. |
| Atomicity | A test-only SQLite trigger failed the head update after the proposed bundle insert. HTTP returned 500, the transaction retained one publication, and the UI still displayed 2 of 2. Removing the trigger allowed sequence 2 to activate with 4 of 4. |
| Web isolation | Alice and Bob signed in to separate workspaces. Anonymous access returned 401. Cross-owner reads/writes returned 404. Missing CSRF returned 419 and a wrong password returned 401. |
| Two-way notes | Local-to-web and web-to-local passed. Identical commands replayed the receipt. Reusing an ID with different input returned 409. A stale browser form displayed its unsaved text and the saved version. An offline loser remained in the local outbox. Simultaneous same-base writers produced one commit and one conflict. |
| Recovery | The server process was killed and relaunched against the same DB and fixture keys. Session access, active publication, note, receipts, conflicts and cursor survived. Re-delivering a command after a simulated lost response advanced the cursor only once. |
| Final test DB inspection | Web SQL contained 5 note changes and 8 command receipts. The adapter contained 1 replica and 3 outbox rows. Both databases returned ok from integrity_check and zero rows from foreign_key_check. |
| Browser | Microsoft Edge 158.0.4370.61, Playwright CLI 0.1.25 and a scratch profile. Alice signed in and saw ART-fixture-1 with version 1.0.0, 544 bytes and screening counts 1 include / 1 exclude. A form edit appeared locally at cursor 1. An edit from the local SQLite adapter appeared in the browser after reload at revision 2. The final ready-demo login and published view were rechecked after rebuilding. |

The HTTP fixtures and browser fixture are separate from the ready demo. The CLI transcript below includes the final test directory. The ready demo listens on IPv4 loopback port 18743 and stores its state under `state/`. The source and evidence can be committed independently of the local executable, keys, credentials, caches and databases. SHA-256 of the tested executable was `a5cda68ecc81719868350e6177ce7156dc8f7c7ae06cd25de458c99e770aa020`.

The SQLite authority migration, an actual Python authority exporter, hosted PostgreSQL, revocation delivery, deletions/tombstones, multi-device reconciliation and power-loss recovery remain unverified. The live checkout and its pre-existing untracked files were left untouched. The sanity checks observed the same main revision, 800-commit divergence and untracked paths before and after the work.

## Final HTTP transcript

~~~text
Fixture directory C:\Users\mouadh\Documents\nexus-web-sync-lab-20261208\app\test-c5jtuaz2
Migrating `0001_sessions`...
Migrating `0002_companion`...
2 migrations ran.
database  577.4ms
Database seeded.
PASS Laravel migrate and db:seed created web SQL and two synthetic logins
PASS both owner views, anonymous denial, cross-workspace read/write denials, CSRF
PASS signed ingest, route/workspace scope, fingerprint and exact-byte digests
PASS receipt replay, conflicting replay, sequence gap, wrong parent, historical replay
PASS failed activation rolled back both imported row and visible result
PASS private note local-to-web and web-to-local; identical and conflicting command replays
PASS stale web form and offline edit surface conflicts; unsaved local intent retained
PASS two simultaneous commands from one base produced one change and one conflict
PASS resend after simulated missing acknowledgement returned one committed note change
PASS process kill/restart retained session, isolation, active result, receipts, note, conflict and cursor
ALL CHECKS PASSED
~~~
