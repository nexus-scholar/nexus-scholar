# Wireframes for the first local review

Proposed React experience for the Go rewrite. The first usability slice runs from Workspaces through a saved draft and protocol preview to an opened review. The user can complete it offline. See the [architecture and release gates](architecture.md) and the [Inception service design](modules/01-contracts-workspaces-inception.md).

```mermaid
flowchart TD
    W[Workspaces] -->|New review| D[New review draft]
    W -->|Resume draft| D
    D -->|Preview protocol| P[Protocol preview]
    P -->|Edit draft| D
    P -->|Create review| G[Confirm Genesis]
    G -->|Committed| R[Review overview]
    G -->|Draft changed| D
    W -->|Open existing review| R
```

## Screen 1 · Workspaces

| Region | Content and actions |
| --- | --- |
| Header | **Workspaces**, search by workspace or review name, **New review**. |
| Workspace list | Workspace name and last activity, with reviews and drafts grouped under it. Opening a review goes to its overview. Opening a draft goes to **Resume draft**. |
| Review and draft rows | Title, template, and status such as **Draft** or **Ready to import sources**. Show **Local only** in the offline release. Add actual sync state when that capability ships. |
| Empty state | **Start a review on this device.** The primary action is **New review**. |

A workspace groups research and access. Each review has its own protocol and history. The first run defaults to a new workspace named after the review, with a workspace selector available when there are existing workspaces. The target workspace is visible in the preview. A workspace name can later be edited independently of the finalized protocol.

## Screen 2 · New review

| Region | Content and actions |
| --- | --- |
| Template picker | **Systematic** answers a focused question. **Scoping** maps evidence and gaps. **Rapid** answers a focused question within stated limits. Each option has a short example question. |
| Review basics | Review title, main question and scope. Give concrete prompts such as population or context, intervention or concept, and outcomes as appropriate to the template. Collect any additional required protocol fields inline with the relevant section. |
| Eligibility | Separate **Include studies that…** and **Exclude studies that…** lists. Show and explain template-related changes before applying them to a populated draft. |
| Advanced | Search databases, year range, languages, screening and verification settings, extraction fields and other supported overrides. Show template defaults and distinguish edits from defaults. |
| Footer | Draft save status, **Save draft and exit**, and **Preview protocol**. Show where to fix validation errors and retain entered values. |

The first durable save creates a draft. Subsequent saves record a revision. Leaving and reopening restores the last saved fields and template version. If two windows edit the same draft, show that a newer revision exists and offer to reload it. Keep the current edits available for copying or reapplying. Show **Saved on this device** only after a successful save.

## Screen 3 · Protocol preview

| Region | Content and actions |
| --- | --- |
| Summary | Review title, destination workspace, template and version. **Edit draft** returns to the same draft. |
| Protocol | Research questions, eligibility and effective search, screening, verification and extraction settings. Show material restrictions even when inherited from the template. |
| Rapid review | List each material shortcut, explain what it changes, and collect its rationale and acknowledgment before confirmation. |
| Confirmation | **Create review** opens a confirmation showing the review title and destination. **Confirm and open review** submits the exact preview fingerprint and draft revision. An expandable technical detail shows the fingerprint. |

Preview does not create a review or protocol record. Confirmation commits the review, protocol version 1, creation audit event and receipt together. If the draft changes after preview, require a fresh preview. If the response is lost, retry the same command and open the review resolved by its receipt. A failed commit leaves the draft available.

## Screen 4 · Review overview

| Region | Content and actions |
| --- | --- |
| Header | Breadcrumb back to Workspaces, review title, template, local status and **Audit trail**. |
| Next action | **Import sources** after Genesis once the import workflow is available. Until then, show **View protocol**. |
| Progress | **Protocol → Sources → Screening → Evidence → Export**. Show which stage is complete, what comes next and what is unavailable in the installed version. |
| Protocol and notes | Show **Finalized protocol · v1** with a read view and separate editable review notes when available. Later amendments require their own confirmation and history. |

On narrow screens, stack the progress and detail panels beneath the next action. Keep visible field labels and logical keyboard order. Move focus to the error summary on a failed submission and return focus to the invoking button when a confirmation closes. Use text and icons for status, with layouts ready for right-to-left languages.

## Usability walkthroughs

| Scenario | What to observe |
| --- | --- |
| First review while offline | Can a new researcher select a template, enter a question and criteria, save, leave, resume, preview and open the review without needing an account? |
| Experienced researcher | Can they change date, language or screening settings and verify the effective values in the preview? |
| Rapid review | Can they explain the shortcuts that will affect the evidence before confirming? |
| Recovery | Can they recover from an invalid field, an outdated preview or a lost confirmation response while preserving their draft and avoiding duplicate reviews? |

The current Go endpoints provide template listing and preview. Durable draft saves, confirmed Genesis and the native review overview depend on G1. Source import and screening follow in G2. This document defines the proposed screens and walkthroughs. It does not report completed usability tests.
