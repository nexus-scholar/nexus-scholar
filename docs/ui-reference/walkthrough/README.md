# Nexus Scholar walkthrough: design review before implementation

## Fieldnotes edition

Open [Nexus-Scholar-Fieldnotes.html](Nexus-Scholar-Fieldnotes.html) for the polished version. The first walkthrough remains available below for comparison. The redesigned shell keeps the current and next stages visible, adds a draft-readiness indicator, puts less decoration on task-heavy screens, and lets a researcher undo their latest practice decision. Counts remain visible as text as well as progress indicators.

Tailwind Dev Kit MCP references consulted: **Sidebar with header**, **Panels** progress steps, **Left-aligned in card** description list, and **With starting points** empty state. The standalone file uses original, adapted markup and CSS. No paid component sources, dependencies, or third-party scripts are bundled. If this direction is approved, reuse the production app’s shadcn primitives for controls and borrow only the relevant Tailwind Plus layout motifs.

Verified in Chrome: sample draft progress, stale preview refusal and refresh, explicit approval, deduplication (8 found, 2 duplicates, 6 to screen), locked Screening until acceptance, undo, six decisions and the evidence form. Checked the opening screen at 390 px with no horizontal scroll. Still needs a usability walkthrough with a first-time researcher.


Open [Nexus-Scholar-Walkthrough.html](Nexus-Scholar-Walkthrough.html) directly in a browser. No install, sign-in, server, AI call or real database is required. Click **Try the sample review**. State is in this page only and resets on reload. Searching and importing use fixed fictional data. The sample uses a systematic review; the other review type labels are for discussion, not separate implemented flows.

## What to review with a first-time researcher

1. **Plan.** Start in the existing Go chat pattern, not a wizard. Put the editable plan alongside it on desktop. Make it clear what the researcher has written or accepted. Ask whether they can tell a chat suggestion from an approved plan.
2. **Check and approve.** Describe what approval changes: it fixes the exact plan and unlocks Find studies; it does not run a search. Try the optional *change in another tab* scenario. Ask the researcher where they would go to fix it and whether their previous acknowledgment should carry over (it should not).
3. **Find studies.** Keep search and file import here, not in chat or Screening. The sample uses two sources to show the overlap: 5 + 3 found, 2 duplicates, 6 to screen. Requiring both sources is for this demo only; production should allow a valid single source. Ask a researcher whether they can tell which figures are provisional and when the list is fixed.
4. **Screen studies.** On the accepted list, show one abstract, the criteria on demand and three choices. Keep an explicit Not sure. The prototype allows revisiting a choice. Production must map the labels to the Go decisions and authorization model, not infer eligibility from a vote. Ask what a researcher would choose for the third sample and why.
5. **Extract evidence.** Introduce extraction as recording what the included studies report. This optional demo is a sample field, not a full-text or inclusion gate, pilot, or port.

**Design gate:** Ask two people who have not seen either app to get from a research question to their first screening decision without a narrated tour. Record wrong turns, stuck points and what they think approval and acceptance do. Resolve confusion before converting the prototype into production UI.

## Reuse shortlist (not a direct transplant)

- **Keep the Go InceptionChat interaction.** See `resources/js/pages/InceptionChat.tsx` for the visual conversation and draft pattern. Integrate the design with production `Research.tsx` and the existing saved revision, preview ID, fingerprint, confirmation acknowledgment and readback. Do not make the prototype's local state the source of truth.
- **Bring over narrow React patterns.** Legacy `StepHeader` and `GatePanel` are small presentation elements: adapt their hierarchy and copy to the Go design system. The legacy `ReadinessList` is an interaction reference for missing answers and recovery links. Avoid copying entire routes, locale plumbing, legacy tokens or Python API calls. See the [screen-to-component map](../legacy-python/reuse-map.md).
- **Discovery and Screening stay distinct.** Reuse the Python source list and import preview, explicit acceptance, then the one-record Triage layout. Go owns source provenance, deduplication counts, accepted snapshot and screening state.
- **Charting means evidence extraction.** In the Python `v1.1.0b7` tag, `apps/research-ui/components/charting-cells.tsx` exports `CellView` and `CellEditor` (typed value controls and named missingness states). Candidates for later adaptation after checking the Go extraction model: field editor, state chips, and provenance/history display. `charting-form-panel.tsx` exports `ChartingFormPanel`; the full panel and `ChartingPage` use Python origin/API, locale, and review-state wiring, so use them as UX references. The demo uses a simple labeled progress bar for visual progress. No graphing library or legacy Charting module was ported.
