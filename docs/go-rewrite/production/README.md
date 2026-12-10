# Nexus Scholar production specification · First release

This is the proposed implementation baseline for the native Go release covering workspace management, Inception, protocol, audit and settings. Existing wireframes are design references. Where a prior proposal differs, this specification governs the first release once adopted.

| Read | Purpose |
| --- | --- |
| [Core and API](core.md) | Ownership, storage, commands, transactions, recovery and access |
| [P0 approval and recovery contracts](p0-contracts.md) | Search intent, stable links, restore ownership, audit binding and proposal disposition |
| [P4 workspace backup and restore](p4-backup-restore.md) | Package format, staged ownership grant, interruption recovery and procedure |
| [Review Desk and AI](review-desk-ai.md) | Screen behavior, protocol coverage, AI workflow and evaluation |
| [Implementation packets and release gates](delivery.md) | Work agents can take, acceptance cases and cutover |

| Existing evidence | Implication for the rewrite |
| --- | --- |
| Go has workspace creation and switching for the prototype, a RIS verification slice and native bundle snapshots. | Keep those behaviors available during development. Build the authoritative workspace and audit model separately and migrate only through explicit adapters. |
| Go lists three review templates and compiles a request in memory. The endpoint requires an existing workspace member. | Reuse the compiler and preserve its goldens. The new service owns draft identity, typed questions, effective values, durable confirmation and onboarding. |
| The legacy tabs combine scientific settings, optional reconnaissance, suggestions, evidence and file-based Genesis. | Separate authored rules from suggestions and reconnaissance. Keep the fields and their meaning visible in the new design. See the [tab field map](../inception-field-map.md). |
| The branded Review Desk simulates persistence and confirmation. | Reuse its brand, checklist and provenance layout. Drive all production status from Go responses. |

**Manual release.** Offline, a researcher can create and reopen a workspace, resume one of several drafts, preview the effective Systematic protocol, approve the exact bytes, and verify its history. The journey ends on a clean local profile that can restore the native backup and resume authorized work. Test the other templates before exposing them in the native UI. Existing compiler compatibility remains covered for all templates.

**Assisted increment.** Keep **Draft with AI** as a primary entry point when enabled. One configured local model can turn a brief into questions, eligibility rules, concepts and extraction fields. The researcher decides material changes individually, then uses the same preview and confirmation. The manual release gate is independent of AI.

**Deferred.** Protocol amendment activation, user-facing legacy import, hosted accounts and sync, live discovery and screening, remote AI, additional AI task modes, provider-profile management, customizable storage locations, appearance controls, advanced audit filters and export-job UI. Show before confirmation that an approved protocol is immutable in this release.

**Design choices after the independent review.** Create the workspace before the draft. Sign off on structured search terms with an explicit language scope and a preview that says **Planned, not run**. Enforce stable draft links through question reorder. Recover local access by an explicit audited restore grant. Verify the approval and its referenced bytes together.
