# OpenCode in this project

Start OpenCode from the repository root. It reads the existing root `AGENTS.md` and discovers the eight shared project skills under `.agents/skills/`. Those files remain the single source of truth for Codex and OpenCode; there is no second copy to maintain.

The project also provides these optional OpenCode agents:

- `nexus-backend`: implementation and maintenance of the Go backend.
- `nexus-testing`: focused application and workflow testing.
- `nexus-reviewer`: read-only review, available as a subagent; shell and edit tools are denied.

Select a primary-capable agent in OpenCode, or ask the current agent to use `nexus-reviewer`. For example: `Use the nexus-reviewer subagent to review my current changes.` Agents inherit the session model unless configured otherwise. No provider, credentials, default model, or approval policy is changed by this setup.

To locate the installed framework's docs from PowerShell, run:

```powershell
go list -m -f '{{.Dir}}/docs' go.laravel.com
```

For skill details, ask OpenCode to load the appropriate skill, such as `@writing-laravel-go-apps` or `@testing-laravel-go-apps`. The skills remain in `.agents/skills/`, including their supporting files.
