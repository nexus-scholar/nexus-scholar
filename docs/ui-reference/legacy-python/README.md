# Nexus Scholar legacy Python UI reference

[Start here](START-HERE.md) · [Reuse map and acceptance checks](reuse-map.md) · [Contact sheet](contact-sheet.jpg) · [Charting walkthrough](charting.md)

Captured on 12 December 2026 through the Windows launcher's **Open in browser** button. It opened `http://127.0.0.1:8770/en/workspaces/` with “Live data from this computer” and footer version `1.1.0b7`. The installed program's bundled `nexus_scholar-1.1.0b7.dist-info` agrees with the footer. The small native window provides launch and process controls. The review flow observed here is the Chrome UI.

## Source provenance

| Source | Revision and role |
| --- | --- |
| Registered Python checkout, `nexus-scholar-harness` | `0baf22ed585c2713090159f8f6ce7d817fce1cab` on `main`. Its React subtree predates the Inception screens used here. |
| Separate `nexus-scholar-harness-demo` checkout | Working tree HEAD `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`. Its local Git object database contains the annotated `v1.1.0b7` tag. The reuse audit read tag objects, with both checkouts left at their original revisions. |
| Release source used for the cross-check | `v1.1.0b7` resolves to `cc0e8fa1132b34812415171cb7d87a6f11ece945`. Its `pyproject.toml`, release notes, route paths, wording and visible behaviors match the installed version. The installed bundle's byte-for-byte correspondence to the tagged tree was unverified. |
| Laravel Go target | `nexus/local` at `4c78c4090d3a04c6eb4237df0319548bcaaece7e`, with existing in-progress changes. The map describes the working tree as inspected, including untracked Corpus and Screening files. Framework version `go.laravel.com v0.2.0`. |

Reopen the exact legacy source with `git -C <demo-checkout> show v1.1.0b7:<repo-relative-path>`. The map abbreviates the common frontend root to `apps/research-ui/` and names component and test files within it.

## Screenshot index

All images show actual application states. Crops and opaque masks remove real review identifiers and private values, along with local folder paths. URLs below use placeholders for record IDs.

| Image | Surface and user action | What the live state shows |
| --- | --- | --- |
| [00 Native launcher](screenshots/00-native-launcher.jpg) | Installed Windows application → **Open in browser** | The launcher says the engine is running and opens the local workspace catalog. |
| [01 Workspace list](screenshots/01-workspaces.jpg) | `/en/workspaces/` from the launcher | Review status and row-level **Open** sit alongside **New workspace** and **New review**. The already active review showed **Open now** and **Go to screening home** farther down the live list. Opening a different row invokes an engine restart according to the release source. |
| [02 New workspace](screenshots/02-workspace-start-empty.jpg) | **New workspace** in `/en/workspaces/` | Inline title field, a folder-name explanation and disabled Create on an empty title. Used **Cancel**. |
| [03 Inception entry](screenshots/03-inception-entry.jpg) | **New review** → `/en/inception/` | Start fresh, start from an existing review and resume saved drafts. The live list had Resume and See what was created actions. |
| [04 Scope](screenshots/04-guided-scope-empty.jpg) | **Resume** on an already empty draft → `/en/inception/scope/?draft=<id>` | A focused topic/year/language form, the missing-topic check and a disabled Continue. Save and exit is offered for an empty draft. |
| [05 Scope validation](screenshots/05-guided-scope-validation.jpg) | Type `20` in **From year**, then clear it on the same page | Inline year error and disabled Save and Continue. This field uses local input state until submission. |
| [05b Shape](screenshots/05b-guided-shape-blocked.jpg) | **4 Shape** → `/en/inception/shape/?draft=<id>` | Protocol choices are grouped around review lens, planned screening size, unit, proof and questions. The empty topic blocked recommended choices and the next step. |
| [05c Concepts and criteria](screenshots/05c-guided-criteria-empty.jpg) | **5 Concepts and criteria** → `/en/inception/criteria/?draft=<id>` | The empty search workbench asks for a concept and explains provider counts before enabling the command. The criterion step reports missing prerequisites. No count was requested. |
| [06 Incomplete preview](screenshots/06-protocol-preview-refused.jpg) | **6 Review and create** on the empty saved draft → `/en/inception/review/?draft=<id>` | Automatic, read-only compile attempt. Missing-answer refusal, a readiness list and links to fix the draft. Creation gate absent. |
| [07 Stale preview](screenshots/07-protocol-preview-stale.jpg) | Open an existing creation receipt and revisit **6 Review and create** | Both completed drafts checked gave the stale Direction refusal. The visible recovery link takes the researcher back to Direction. The fixture below covered the successful path. |
| [08 Creation receipt](screenshots/08-protocol-receipt.jpg) | **See what was created** → `/en/inception/done/?draft=<id>` | Previously recorded creation receipt, with folder and fingerprint and a separate Open action. The next instruction is to open the workspace and import results. |
| [09 Corpus handoff](screenshots/09-corpus-handoff.jpg) | **Discovery** → **7 Hand-off** → `/en/discovery/handoff/` | Previously accepted snapshot. The explicit **Go to screening** link reached the active review's Screening Home. |
| [10 Import history](screenshots/10-import-history.jpg) | Screening Home → **What was imported** → `/en/screening/import/` | Accepted corpus with database provenance and a frozen state. Live source staging and acceptance were outside this read-only walkthrough. |
| [11 Screening Home](screenshots/11-screening-home.jpg) | Primary **Screening**, then **Go to screening** from handoff → `/en/screening/home/` | The active workspace was already published, with progress, batch coverage, triage and import history. |
| [12 Empty Triage](screenshots/12-screening-triage-empty.jpg) | **Open triage** → `/en/screening/triage/` | No remaining records. Completion screen offers Publish, Agreement and Screening Home as navigation. |

**Also observed.** The **Start from an existing review** route offers a local workspace or a protocol file and explains that imported questions and criteria need checking. No file was chosen. Discovery Overview showed the sequence and status for Plan, Recall, Harvest, Import, Duplicates, Report and Hand-off.

## Isolated fixture walkthrough

The temporary loopback servers used the tagged Python backend, the installed build's bundled React assets, the demo checkout's existing Python environment and a separate scratch workspace root. I verified **Start a new review** on the empty fixture root, then used **Resume** on a draft seeded from the release's Inception API test to reach the positive preview. Source staging used the tagged `tests/kits/search/fixtures/imports/rejections.ris`. All writes below targeted disposable data.

| Image | Surface and user action | What the fixture showed |
| --- | --- | --- |
| [13 Compiled protocol](screenshots/13-fixture-protocol-preview.jpg) | **Resume** → **6 Review and create** → `/en/inception/review/?draft=<id>` | A valid compilation displayed the method and verbatim criteria. The detail crop was taken revisiting the step after creation and also shows the existing-workspace check. |
| [14 Creation gate](screenshots/14-fixture-confirmation-gate.jpg) | Review page → **Create the workspace** | The action describes the protocol, criteria and audit entries it writes. The crop was taken revisiting the step. Creation was clicked once on the initial fresh draft. |
| [15 Fresh receipt](screenshots/15-fixture-confirmation-receipt.jpg) | **Create the workspace** → `/en/inception/done/?draft=<id>` | The new receipt showed a fingerprint and a separate **Open the workspace** action. |
| [16 Opened workspace](screenshots/16-fixture-workspace-open.jpg) | **Open the workspace** → `/en/screening/home/` | The launcher switched to the new fixture folder. Its landing offered **Import your search results** because the review had no corpus. The catalog's active-row link also opened this workspace later. |
| [17 Import form](screenshots/17-fixture-import-form.jpg) and [18 Staged export](screenshots/18-fixture-import-staged.jpg) | **Import your search results** → `/en/screening/import/` → choose the RIS fixture → **Add this file** | Four imported records were staged. The source could still be removed and the counts were marked as a preview. **Review and accept on the Hand-off** led to the freeze step. |
| [19 Corpus preview](screenshots/19-fixture-corpus-acceptance.jpg) and [19a Accept button](screenshots/19a-fixture-accept-button.jpg) | **Review and accept on the Hand-off** → `/en/discovery/handoff/` | The gate showed the source mix and what would be frozen. The corpus had to be accepted explicitly before it could be handed to Screening. |
| [20 Corpus refusal](screenshots/20-fixture-corpus-refusal.jpg) | **Accept this corpus** on the original long fixture path | The engine returned `ACCEPT_CORPUS_REFUSED` with an atomic file write error. The UI reported that nothing was frozen. The same staged review succeeded after copying the fixture to a shorter scratch path. |
| [21 Corpus accepted](screenshots/21-fixture-corpus-accepted.jpg) | **Accept this corpus** on the shorter fixture path | The accepted state showed its own snapshot identity and four studies. **Go to screening** reached the new review's Screening Home. |
| [22 Prepared Screening](screenshots/22-fixture-screening-ready.jpg) | **Go to screening** → `/en/screening/home/` → **Prepare batches** → **Prepare now**, then return to Home | Before Prepare, Screening explained that a batch was needed. After local preparation, one batch contained four records and all four still needed review. |
| [23 Populated Triage](screenshots/23-fixture-triage-record.jpg) | **Open triage** → `/en/screening/triage/` | The first record showed its title, missing abstract, optional checklist and manual decision actions. No decision was cast. |

**Code-only.** The [reuse map](reuse-map.md) covers release components and tests for recon, proposal decisions, replacement and other transitions outside the walkthrough. The Python route uses a guided wizard. The name `InceptionChat` refers to the current Go prototype, and no matching component was found in the tagged Python React tree.

The tagged release also contains a prior scratch-wheel walkthrough in `docs/roadmap/milestones/R-1.1.0b7.md`. It records successful creation with synthetic data and an engine restart that did not return during workspace switching. That walkthrough is historical release evidence. This package's screenshots come from the live sessions described here.

**Remaining gaps.** The installed engine points at the user's existing workspace root, so its other workspace rows were left unopened. The fixture exercised the restart through **Open the workspace**. Other file formats, provider search, AI proposals, screening decisions and publication were outside the walkthrough. Existing reviews and settings were preserved.
