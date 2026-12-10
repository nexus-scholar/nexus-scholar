# Nexus Scholar

Local-first research engine for authoring, approving and auditing review protocols. The core is Go; Laravel for Go provides the local web shell and React the interface. Python is a reference implementation and legacy import source, never a runtime dependency for new reviews.

## Status

Implemented in this checkout:

- Local workspaces with a device catalog and per-workspace SQLite storage.
- Inception drafts with immutable revisions, idempotent saves and stale-revision conflicts.
- Systematic protocol preview compiled from the draft (`nexus-native-protocol-v1`).
- Exact-byte protocol confirmation (Genesis) with an immutable version 1, receipt and audit event.
- Hash-chained audit history, verification and event-log export.
- Verified workspace backup and staged restore with local ownership recovery.

Planned, not run: literature search and providers, corpus import, screening, extraction, synthesis and AI assistance. Approving a protocol never executes a search; the status stays **Planned, not run**.

## Requirements

- Go 1.27 or later.
- Node 22.18, 24.11 or later for frontend assets.
- PowerShell 7 for the local scripts (Windows is the tested platform).

## Run

```powershell
npm.cmd ci
npm.cmd run build
go run .
```

`go run .` opens the research app in your browser on a random loopback port. Other entry points:

| Command | What it runs |
| --- | --- |
| `go run . research:serve` | The research app on `127.0.0.1:18749` (override with `NEXUS_RESEARCH_PORT`), printing a one-time launch URL instead of opening a browser. |
| `go run . serve` | The legacy demo app (Laravel starter routes plus the `nexus/` prototype). |
| `.\nexus.ps1 build` / `init` / `serve` | The legacy demo with its own `.local/` database and key. |

Research data lives in `NEXUS_DATA_ROOT` or the user config directory (`NexusScholar`). The legacy demo keeps its separate database in `.local/`.

## Verify

```powershell
go test ./...
go vet ./...
npm.cmd run types:check
.\verify-local.ps1   # builds the app and runs the PowerShell end-to-end workflow
```

The test suite covers exact canonical bytes against pinned Python goldens, draft and confirmation races, audit tampering, idempotent replay and backup/restore interruption.

## Documentation

- [Documentation index](docs/README.md)
- [Independent Go rewrite plan](docs/go-rewrite/README.md)
- [Full project review and phased plan](docs/go-rewrite/full-project-review.md)
- [Local runbook](docs/NEXUS.md) and [Inception backend notes](docs/INCEPTION.md)

## License

The Laravel for Go starter is MIT licensed. See [LICENSE.md](LICENSE.md) and [THIRD-PARTY-LICENSE.md](THIRD-PARTY-LICENSE.md). Bundled font licenses are in `resources/fonts/`.
