# Nexus Scholar UI analysis and Review Desk design

The installed Windows app observed in Chrome was **1.1.0b7**. The walkthrough covered Workspaces, Start a review, Scope and the incomplete-draft state of Review and create. It used an existing empty draft and stopped before making research changes. The source review covers the pinned Python checkout’s brand book, layout, Inception components and available reference screenshots. Findings outside the live walkthrough describe the checked-in design or source.

| Area | What the legacy UI does | Effect on the researcher | Review Desk treatment |
| --- | --- | --- | --- |
| Workspaces | Shows title, folder path, status, last activity and separate New workspace and New review actions. | Recovering a workspace is possible. Two creation actions and long paths compete with the goal of starting a review. | One review entry point, searchable workspace groups, and draft and review states in the same register. Destination is explicit during setup. |
| Draft discovery | Lists saved drafts on the Inception landing screen. Some rows expose raw IDs and already-created workspace state. | Resume is reliable but requires knowing which screen owns it. Identifiers distract from the title and status. | Resume from Workspaces. Move identifiers into the audit view. |
| Scope | Starts with a plain-language question but asks about dates and language immediately. A six-step strip and a global guidance panel appear together. | The next form field is clear. The total process looks heavier, and time and language limits may be adopted before the question is settled. | Start with three review types and a short editable protocol. Show search limits in Advanced and surface their effective values at preview. |
| Draft feedback | Announces when a draft was saved. | Researchers can leave with confidence. | Keep visible save feedback, add an explicit save-and-exit action and distinguish browser storage from session-only fallback. |
| Readiness | Links missing requirements to their relevant steps and exposes check details. | This is a strong recovery mechanism. Repeated blockers in the banner, tabs and content dilute it. | One live checklist with field links. Keep detailed validation next to the relevant input. |
| Protocol confirmation | The last step mixes metadata entry, missing inputs and protocol checking. | The researcher may still be fixing earlier choices while trying to verify the result. | Separate the editable draft from a protocol ledger and one confirmation panel. Label each rule as user-entered, inherited or unset. |
| Post-creation | The live workspace list leads toward screening, with status tied to the workspace’s current state. | Useful for returning researchers. A new review needs a clear first action and an obvious route back to its protocol. | Give Sources one next action and put the finalized protocol, stage status and audit trail nearby. |

The original brand is a research record on a cool gray ground. The wordmark is set in Literata with no standalone icon. Public Sans carries controls and prose. IBM Plex Mono is reserved for identifiers. The prototype embeds Latin subsets of these fonts and their licenses for offline use.

| Role | Legacy token | Use in the prototype |
| --- | --- | --- |
| Ground, surface and rule | `#f5f6f8`, `#ffffff`, `#d5dae1` | Page, sheets and ledger rules |
| Ink and muted ink | `#16202b`, `#55616e` | Text hierarchy |
| Archive blue and tint | `#24456e`, `#e8eef7` | Main action, selected template, focus and confirmation |
| Provenance ochre | `#9a5f10` | Where a protocol setting came from |
| Pending, blocked, complete | `#8a4a00`, `#9b1c1c`, `#1f6a3d` | Readiness, validation and completed work |

The distinctive interaction is the transition from **draft** to **research record**. The draft shows what is missing. The preview shows what will govern the review and where each rule originated. The opened review separates the finalized protocol from the work still to be done. No photos, dashboard metrics or decorative logo are needed for this workflow.

## Validate the prototype

1. Try starting from a blank draft. Check whether each missing field is obvious and whether clicking the checklist takes you to it.
2. Try the sample, change the template and set an explicit year or language. At preview, verify that you can tell template settings from your own.
3. Choose Rapid and check whether you can explain the shortcuts before acknowledging them.
4. Confirm creation and find the protocol version, next action and audit event.

The prototype covers one browser-local draft slot, simulated review confirmation and a mock audit event. The Sources action explains the next stage. It does not import files. Legacy localization, RTL and dark mode are outside this English light-theme pass. Production needs server-side revisions and confirmation, keyboard and contrast checks, plus separate Arabic and French reviews.

Sources in the Python checkout include `docs/ux/brand/BRAND_BOOK.md`, `docs/ux/brand/tokens.json`, `apps/research-ui/app/theme.css`, and the `workspaces-screen`, `inception-start`, `inception-frame`, `inception-scope` and `inception-review` components.
