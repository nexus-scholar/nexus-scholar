# Nexus Scholar · local runbook

Nexus runs on this device without an account, a hosted process or Python.

## Windows quick start

Use PowerShell 7 from this folder. Go 1.27+ and Node 22.18/24.11+ are required.

```powershell
npm.cmd ci
npm.cmd run build
go run .
```

`go run .` opens the research app in your browser on a random loopback port. To run it on a fixed port and open the printed one-time URL yourself:

```powershell
go run . research:serve   # 127.0.0.1:18749, override with NEXUS_RESEARCH_PORT
```

The `serve` command runs the framework starter app (welcome page, health and version API) instead:

```powershell
go run . serve
```

## Data

Research workspaces live in `NEXUS_DATA_ROOT` or the user config directory (`NexusScholar`). Each workspace is a directory with its own `workspace.sqlite`; the device catalog is `catalog.sqlite` at the root. Back up a workspace from the Research UI and restore it on another installation to take local ownership of an independent copy.

## Verification

```powershell
.\verify-local.ps1
```

The script runs `go test ./...`, `go vet ./...`, builds the app and smoke-tests the research server on a disposable loopback port and data root. It writes only under `.test-runs/`.

## Packaging

Build a stamped release binary and, when Inno Setup 6 is installed, the Windows installer:

```powershell
.\release.ps1 -Version 0.1.0
```

The script runs `verify-local.ps1`, installs dependencies, builds the frontend, stamps the version and commit into the binary (reported by `/api/version`), and writes `dist/nexus.exe`. Inno Setup then compiles `packaging/nexus-scholar.iss` into `dist/NexusScholar-<version>-setup.exe`.

The installer is per-user. It installs the executable and the built frontend under `%LOCALAPPDATA%\Programs\Nexus Scholar`, keeps research data in `%AppData%\NexusScholar` across upgrades and uninstall, and only one Nexus process may use a data root at a time - a second launch exits with a message instead of racing the workspace audit chain.
