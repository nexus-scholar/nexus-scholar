# Nexus Scholar

**A local-first workspace for defining, approving, and auditing systematic review protocols.**

A review team needs to know exactly what it approved before searching for studies. Nexus Scholar turns a structured draft into a versioned protocol with a fingerprint and an approval receipt. The workspace keeps the draft history, approved protocol, and audit events together so the team can inspect its decisions and recover the same record from a backup.

## From research question to approved protocol

1. **Define the review.** Create a workspace and record the research questions, eligibility criteria, and search intent in a structured draft.
2. **Review the protocol.** Generate a preview from a saved revision. Inspect its content and required acknowledgments before approving it.
3. **Approve a specific revision.** Approval records the exact previewed content as immutable protocol version 1, along with its fingerprint and receipt.
4. **Verify and recover the record.** Inspect or export the hash-chained audit history. Back up the workspace and verify the package during staged restore.

## Current scope

The manual protocol workflow is implemented. Literature search, corpus import, screening, extraction, synthesis, and AI assistance are planned. After approval, the review remains **Planned, not run**.

## Run locally

Requires Go 1.27+ and Node.js 22.18+ on the 22.x line or 24.11+. Windows is the tested platform.

~~~powershell
npm.cmd ci
npm.cmd run build
go run .
~~~

The launcher opens a browser session on a loopback address. Research data stays in the local NexusScholar user configuration directory. Set the `NEXUS_DATA_ROOT` environment variable to use another location.

## Architecture and verification

Go compiles and validates protocols. SQLite stores the workspace catalog, draft revisions, approval receipts, and audit records. Laravel for Go serves the application, and React renders the Review Desk.

~~~powershell
go test ./...
go vet ./...
npm.cmd run check
~~~

The Go suite checks canonical protocol bytes against reference fixtures and covers concurrent approvals, retry behavior, audit corruption, and backup and restore.

- [Local runbook](docs/NEXUS.md)
- [Protocol compiler and approval flow](docs/INCEPTION.md)
- [Product specification and release scope](docs/go-rewrite/production/README.md)
- [Documentation index](docs/README.md)

## License

See [LICENSE.md](LICENSE.md) and [third-party notices](THIRD-PARTY-LICENSE.md). Bundled font licenses are in `resources/fonts/`.
