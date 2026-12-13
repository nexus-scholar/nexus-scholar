# Legacy Charting reference

[Charting contact sheet](charting-contact-sheet.jpg) · [Full journey index](README.md) · [Review Refactor handoff](START-HERE.md)

The installed launcher was closed and its browser port refused the connection during this pass. The captures use the installed `1.1.0b7` React bundle with the tagged Python backend at `cc0e8fa1132b34812415171cb7d87a6f11ece945`. The browser followed **Screening Home → Chart the included studies** on a disposable published fixture. The tagged screening/export tests generated three synthetic decisions, of which one Include and one Unclear became the two Charting rows. The form was seeded from the tagged form test. The fixture setup recorded a numeric value with a source locator and a separate Not reported cell, then verified that the protocol bytes were unchanged.

Using a fixture matters here. The release test `test_the_form_is_seeded_once_from_the_protocol_and_the_protocol_is_never_written` shows that the first Charting read can initialize the separately versioned form and write its audit event. All browser actions here were navigation, view changes, disclosures or focus changes. No cells, statuses, decisions, amendments or pilot values were edited through the browser. No downloads, attachments, provider lookups or AI jobs were started.

## Screenshot index

| Capture | Route and action | Observed behavior |
| --- | --- | --- |
| [24 Full text table](screenshots/24-charting-full-text-table.jpg) | Published Screening Home → **Chart the included studies** → `/en/charting/` | The same published set opens in Full text by default. The columns put discovery round, retrieval status, file and full-text decision beside each study. One usable primary continuation sits above the grid. |
| [25 Typed Charting grid](screenshots/25-charting-typed-grid.jpg) | **Charting** tab → `/en/charting/?view=charting` | The view switches to the configured extraction fields. The numeric value, Not reported value and open required cells each have distinct text. Pilot and No full text are visible with the affected study. |
| [26 Form panel](screenshots/26-charting-form-panel.jpg) | **Form** on the Charting grid | The drawer keeps the grid visible and identifies pilot values, editable column definitions and amendments. Opening the drawer does not require changing a column. |
| [27 Study detail without full text](screenshots/27-charting-study-no-full-text.jpg) | **Chart the next study** → `/en/charting/study/?view=charting&id=<study>` | The study and evidence sit beside the typed form. Retrieval, eligibility and extraction controls have their own headings. The missing abstract and missing full text are stated explicitly. |
| [28 Saved value and locator](screenshots/28-charting-saved-field.jpg) | **Next study**, then keyboard focus near **Images** | The saved value `12`, pilot marker and “Synthetic methods, p. 2” locator reappear together. **Back to the table** restored Charting view and grid focus. |
| [29 Report and export options](screenshots/29-charting-report.jpg) | **Export and methods** → `/en/charting/report/` | Report-level full-text counts distinguish database and citation-chasing rounds. The page offers distinct full-text CSV, Charting CSV and workbook formats. No export ran. |
| [30 Methods and open work](screenshots/30-charting-methods.jpg) | Keyboard focus near **Copy paragraph** | The methods text discloses the pilot, missingness and charting without retrieved full text. Notes name open records and required cells. No paragraph was copied. |
| [31 Empty filtered view](screenshots/31-charting-empty-filter.jpg) | Return to Charting → **Show → Included at full text** | “No study in this view” leaves the filter and overall counts visible. The two studies in the wider set were still present. |

## Screen-to-component map

Legacy React paths are relative to `apps/research-ui/` at the tag. Incoming route props are `locale` on the four screen-level exports. The backend under `src/scholar_harness/console/api/charting.py` owns the table, form, events, attachments and reporting through `lib/charting-api.ts` and the packaged browser proxy.

| Screen | Component and inputs | Dependencies and disposition |
| --- | --- | --- |
| Published entry, Full text and Charting grid | `components/screening-home.tsx` → `ScreeningHome`; `components/charting-page.tsx` → `ChartingPage` and internal `ChartingScreen` | `ChartingTable`, route view/filter/row state, focused cell, row selection, pending writes, export and lookup controls. **Borrow UX only** for the shared table, visible filters and grouped row actions. The page couples many Python commands and browser-specific keyboard handlers. |
| Column form and pilot | `components/charting-form-panel.tsx` → `ChartingFormPanel` | Form/version, seen names, read-only flag and save/close/reload callbacks. Python form update and pilot endpoints, local draft plus amendment state. **Reuse after adapting to Go** for the panel layout and version/conflict messaging once Go owns the form lifecycle. |
| Study work surface | `components/charting-study.tsx` → `ChartingStudyPage` | Study ID from the URL, current filtered order, source status, eligibility, field state, pending saves and focus. Python table, record, event and attachment APIs. **Borrow UX only** for study/form split view, stable return-to-row behavior and field-adjacent evidence. |
| Cell states and editor | `components/charting-cells.tsx` → `CellView`, `CellEditor`, `NotReportedMark`, `NotApplicableMark`, `NoFullTextMark`, `ChartAgainMark`, `HistoryLine` | Typed column/cell props, locale/status labels, history and callbacks. **Reuse after adapting to Go** for small rendering pieces. Map states from the Go contract and use its tokens and typed input rather than copying legacy save logic. |
| Counts, methods and export | `components/charting-report.tsx` → `ChartingReport`; `components/charting-export-lines.tsx` → `ExportLines` | Publication-scoped counts, fact projection, methods and export commands. **Borrow UX only.** Keep report counts distinct from outstanding work and bind downloads to the same versioned authority. |
| Open-access lookup and attachments | `components/charting-fetch.tsx` → `FetchBadge`, `PlanBlock`, `PendingFile`, `TriedDisclosure` | Lookup plan, run, candidates and researcher confirmation from Python; attached-file controls also live on the grid and study. **Omit from first tranche.** A later Go acquisition contract can reuse the source, status and explicit confirmation affordances. |

## Go landing point and acceptance

The inspected Go worktree exposes [Corpus and Screening](../../../resources/js/research/CorpusWorkflow.tsx) and a [screening collection API](../../../handlers/researchworkspaces/screening.go). The [protocol compiler](../../../internal/inception/compiler.go) has `matrix_dimensions`. The current research routes and [React view contract](../../../resources/js/research/api.ts) stop at Screening for this journey. A Charting implementation still needs a Go-owned, current publication or explicitly accepted eligibility boundary. See the existing plans for [publication and currentness](../../go-rewrite/modules/02-corpus-screening-authority.md), [document provenance](../../go-rewrite/modules/04-documents-retrieval-evidence.md) and [reporting projections](../../go-rewrite/modules/05-synthesis-reporting-exports.md).

The first useful slice is a read-only published set, Full text and Charting views over that set, and a study route that returns focus to the originating row and filter. Charting writes can follow once publication identity, typed form/version and durable event rules exist. Keep title/abstract screening, retrieval, full-text eligibility and typed extraction as separate states.

1. Render included and unresolved title/abstract records from the same versioned publication. Refuse an unavailable or stale publication and show its recovery route. Assert empty-filter text independently from the publication total.
2. Open a record from a filtered table, move within the filtered set, and return to the original view and row. On a narrow viewport keep study context before the form and preserve keyboard focus. Cover absent abstract and absent verified full text independently.
3. Render typed values, an empty cell, Not reported and Not applicable distinctly. When editing is implemented, verify the stored value, source locator, pilot/form version and stale edit refusal across reload. Form amendments must retain prior values and leave the signed protocol bytes identical.
4. Render report numbers and methods from the same publication and Charting events. Reconcile open work separately from PRISMA statuses. Test stale publication, safe spreadsheet text and explicit export behavior before exposing download controls.

Release source tests include `charting.row-layout.test.tsx`, `charting.charting-view.test.tsx`, `charting-study.keymap.test.tsx`, `charting-study.focus-race.test.tsx`, `charting-study.no-fulltext.test.tsx`, `charting-study.history.test.tsx` and `charting.report.counts.test.tsx`. Attachment, amendment writes, undo, export materialization, mobile and lookup remain outside the browser walkthrough.

Six tagged Python tests passed in scratch. They covered published-row eligibility, one-time form initialization with unchanged protocol bytes, typed cells and locators, form changes that retain history, methods counts, and spreadsheet text safety.
