# Nexus Scholar · Laravel Go (local)

The primary entry point is now the local research app: run `go run .` from the repository root to open it, or `go run . research:serve` to bind `127.0.0.1:18749` and print a one-time launch URL. The runbook below describes the legacy demo surface, which remains available through `serve` and the `nexus.ps1` scripts.

A fresh checkout of the official Laravel Go starter (v0.2.0, c4f6c76), with the Nexus functionality ported from commit 76f376a into the `nexus/` package. The original project is not a runtime dependency. No existing SQLite state, app keys, or live research data were imported.

## Windows quick start

Use PowerShell 7 from this folder. Go 1.27 or later is required. The scripts optionally reuse the already installed test SDK on this PC; they do not install a toolchain or edit your system PATH. Node 24.11+ (24.x) is suitable for building the official starter's frontend.

```powershell
npm.cmd ci
npm.cmd run build
.\nexus.ps1 build
.\nexus.ps1 init
.\nexus.ps1 serve
```

Open http://127.0.0.1:18748/. Stop the foreground server with Ctrl+C. The app binds only to loopback; its separate demo database and local key live in the ignored `.local/` directory. No browser task, watcher, queue worker, or background service is required.

| Account | Demo password |
| --- | --- |
| owner@nexus.local | nexus-owner-demo |
| member@nexus.local | nexus-member-demo |

Use **Open existing project** to upload `nexus/fixtures/native-open-project.nexus.json`. The verified export, exact bytes, hash checks, and source-to-study lineage are available read-only. Use **Import audit** for the RIS path, with `nexus/new-example.ris` and `nexus/protocol.json`. The scaffold's sample welcome, version, and health routes are at `/framework`, `/api/version`, and `/up`.

## Verification

Run `.\nexus.ps1 test` after building frontend assets. It compiles the app, runs Go tests, creates a disposable SQLite database in `.test-runs/`, runs the HTTP workflow on an available loopback port, and stops its own server. Run `python verify.py` after building to also check byte-for-byte RIS storage and transaction rollback against SQLite.

The app reads the pinned Python harness export profile; run `python export_project.py --help` for the export command. Hashes check consistency, not the identity of the sender. Bundles are unsigned. This local build uses synthetic demo accounts and does not implement live bidirectional sync, write back to Python, or deploy to the web.
