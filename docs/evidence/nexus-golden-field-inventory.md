# Golden workspace metadata inventory

Checkout `C:/Users/mouadh/Documents/nexus-scholar-harness-demo` at `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`; workspace `workspaces/golden-uav-30-run-2026-11-06`. Observed fixture/run, not evidence of a live study. Paths are workspace-relative. Extracted 2026-12-08, no values printed. Object keys retain first-seen order; array element shapes are merged across all entries, so fields may occur in different records. `[]` marks array elements; `<dynamic-key>` redacts apparent identifiers/map keys. Empty arrays cannot reveal element shape. Secret/config files, logs and free text are named but not read. Schema observations are not universal contracts.

## `.env.example`

Filename observed; contents not examined.

## `.harness-console/jobs/job_123421ca/stdout.log`

Filename observed; contents not examined.

## `.harness-console/jobs/job_64d3ca98/stdout.log`

Filename observed; contents not examined.

## `.harness-console/jobs/job_9294a78b/stdout.log`

Filename observed; contents not examined.

## `.harness-console/jobs/job_d50fce31/stdout.log`

Filename observed; contents not examined.

## `.harness-console/jobs/job_ebf9eea0/stdout.log`

Filename observed; contents not examined.

## `.mcp.json`

Filename observed; contents not examined.

## `artifacts/corpus_snapshot/ART-corpus-9dbb730d44d415546f625ad9c36ee48b.json`

- `artifact_id`: string
- `artifact_type`: string
- `corpus_fingerprint`: string
- `created_at`: string
- `data`
  - `corpus_id`: string
  - `identity_algorithm_version`: string
  - `record_to_study`
    - `<dynamic-key>`: string
  - `studies`
    - `[]`
      - `alias_ids`
        - `[]`
          - `<scalar>`: string
      - `external_ids`
        - `doi`
          - `[]`
            - `<scalar>`: string
      - `publication_year`: number
      - `source_record_ids`
        - `[]`
          - `<scalar>`: string
      - `study_id`: string
      - `title`: string
- `inputs`
  - `[]`: <empty>
- `producer`
  - `commit`: string
  - `package`: string
  - `version`: string
- `protocol_fingerprint`: string
- `run_id`: string
- `schema_version`: string
- `workspace_id`: string

## `artifacts/screening_batch/ART-7900fec348dfbdb7b66aa5a262dea511.json`

- `artifact_id`: string
- `artifact_type`: string
- `corpus_fingerprint`: string
- `created_at`: string
- `data`
  - `batch_id`: string
  - `batch_index`: number
  - `binding`
    - `corpus_fingerprint`: string
    - `criteria_renderer_version`: string
    - `dedup_configuration_hash`: string
    - `preparation_run_id`: string
    - `protocol_fingerprint`: string
    - `screening_run_id`: string
  - `candidates`
    - `[]`
      - `abstract`: string
      - `study_id`: string
      - `title`: string
- `inputs`
  - `[]`
    - `artifact_id`: string
    - `sha256`: string
- `producer`
  - `commit`: string
  - `package`: string
  - `version`: string
- `protocol_fingerprint`: string
- `run_id`: string
- `schema_version`: string
- `workspace_id`: string

## `artifacts/screening_batch/ART-d1aa3d5d913169951782f97fb3537485.json`

- `artifact_id`: string
- `artifact_type`: string
- `corpus_fingerprint`: string
- `created_at`: string
- `data`
  - `batch_id`: string
  - `batch_index`: number
  - `binding`
    - `corpus_fingerprint`: string
    - `criteria_renderer_version`: string
    - `dedup_configuration_hash`: string
    - `preparation_run_id`: string
    - `protocol_fingerprint`: string
    - `screening_run_id`: string
  - `candidates`
    - `[]`
      - `abstract`: string
      - `study_id`: string
      - `title`: string
- `inputs`
  - `[]`
    - `artifact_id`: string
    - `sha256`: string
- `producer`
  - `commit`: string
  - `package`: string
  - `version`: string
- `protocol_fingerprint`: string
- `run_id`: string
- `schema_version`: string
- `workspace_id`: string

## `artifacts/screening_decisions/ART-8b19fc9ba55b1cca7a2e535a1489b04e.json`

- `artifact_id`: string
- `artifact_type`: string
- `corpus_fingerprint`: string
- `created_at`: string
- `data`
  - `batch_id`: string
  - `binding`
    - `corpus_fingerprint`: string
    - `criteria_renderer_version`: string
    - `dedup_configuration_hash`: string
    - `preparation_run_id`: string
    - `protocol_fingerprint`: string
    - `screening_run_id`: string
  - `decisions`
    - `[]`
      - `decided_at`: string
      - `decision`: string
      - `decision_id`: string
      - `method`: string
      - `model_id`: null
      - `parent_decision_ids`
        - `[]`: <empty>
      - `prompt_version`: null
      - `reason`: string
      - `screener_id`: string
      - `study_id`: string
- `decision_file_sha256`: string
- `inputs`
  - `[]`
    - `artifact_id`: string
    - `sha256`: string
- `producer`
  - `commit`: string
  - `package`: string
  - `version`: string
- `protocol_fingerprint`: string
- `run_id`: string
- `schema_version`: string
- `workspace_id`: string

## `artifacts/screening_decisions/ART-e491a17d5bf2374410c2aca1b6f2139e.json`

- `artifact_id`: string
- `artifact_type`: string
- `corpus_fingerprint`: string
- `created_at`: string
- `data`
  - `batch_id`: string
  - `binding`
    - `corpus_fingerprint`: string
    - `criteria_renderer_version`: string
    - `dedup_configuration_hash`: string
    - `preparation_run_id`: string
    - `protocol_fingerprint`: string
    - `screening_run_id`: string
  - `decisions`
    - `[]`
      - `decided_at`: string
      - `decision`: string
      - `decision_id`: string
      - `method`: string
      - `model_id`: null
      - `parent_decision_ids`
        - `[]`: <empty>
      - `prompt_version`: null
      - `reason`: string
      - `screener_id`: string
      - `study_id`: string
- `decision_file_sha256`: string
- `inputs`
  - `[]`
    - `artifact_id`: string
    - `sha256`: string
- `producer`
  - `commit`: string
  - `package`: string
  - `version`: string
- `protocol_fingerprint`: string
- `run_id`: string
- `schema_version`: string
- `workspace_id`: string

## `audit/artifact_registry.json`

- `artifacts`
  - `<dynamic-key>`
    - `accepted_at`: string
    - `artifact_type`: string
    - `path`: string
    - `producer`
      - `commit`: string
      - `package`: string
      - `version`: string
    - `run_id`: string
    - `sha256`: string
- `contract_version`: string

## `audit/journal.jsonl`

Nonempty parsed JSON lines: 120; malformed lines: 0.
- `timestamp`: string
- `event_id`: string
- `action`: string
- `agent_or_tool`: string
- `description`: string
- `parameters`
  - `title`: string
  - `slug`: string
  - `rqs`
    - `[]`
      - `<scalar>`: string
  - `source_workspace`: string
  - `rule`: string
  - `artifact_id`: string
  - `artifact_type`: string
  - `payload_hash`: string
  - `before`
    - `blinding`: string
    - `mode`: string
  - `after`
    - `blinding`: string
    - `mode`: string
  - `device`: string
  - `first_event_id`: string
  - `last_event_id`: string
  - `proposal_id`: string
  - `study_id`: string
  - `model`: string
  - `task_version`: string
  - `screener_id`: string
  - `batch_index`: number
  - `snapshot_fingerprint`: string
  - `approval_fingerprint`: string
  - `operator_identity`: string
  - `superseded`: boolean
  - `request_id`: string
  - `batch_artifact_id`: string
  - `batch_sha256`: string
  - `decision_file_sha256`: string
  - `decisions_artifact_id`: string
  - `code`: string
  - `detail`: string
  - `generation_id`: string
  - `generation_fingerprint`: string
  - `supersedes`: null
- `inputs`
  - `[]`: mixed
- `outputs`
  - `[]`: mixed
- `metrics`
  - `records`: number
  - `agent_include`: number
  - `clear_exclude`: number
  - `borderline_exclude`: number
  - `parent_count`: number
  - `discovered_papers`: number
  - `deduped_papers`: number
  - `verified_papers`: number
  - `included_papers`: number
  - `excluded_papers`: number
  - `downloaded_pdfs`: number
  - `extracted_markdowns`: number
  - `reconciliation`
    - `status`: string
    - `declared`
      - `deduped_papers`: number
      - `discovered_papers`: number
      - `downloaded_pdfs`: number
      - `excluded_papers`: number
      - `extracted_markdowns`: number
      - `included_papers`: number
      - `verified_papers`: number
    - `actual`
      - `discovered_papers`: number
      - `deduped_papers`: number
      - `verified_papers`: number
      - `included_papers`: number
      - `excluded_papers`: number
      - `downloaded_pdfs`: number
      - `extracted_markdowns`: number
    - `mismatches`
      - `[]`
        - `key`: string
        - `declared`: number
        - `actual`: number
    - `corpus_present`: boolean
    - `sources`
      - `discovered_papers`
        - `[]`
          - `<scalar>`: string
      - `deduped_papers`
        - `[]`: <empty>
      - `verified_papers`
        - `[]`
          - `<scalar>`: string
      - `included_papers`
        - `[]`: <empty>
      - `excluded_papers`
        - `[]`: <empty>
    - `selected`
      - `discovered_papers`
        - `[]`
          - `<scalar>`: string
      - `deduped_papers`
        - `[]`: <empty>
      - `verified_papers`
        - `[]`
          - `<scalar>`: string
      - `included_papers`
        - `[]`: <empty>
      - `excluded_papers`
        - `[]`: <empty>
    - `unclassified`
      - `[]`
        - `path`: string
        - `state`: string
        - `count`: number
        - `role`: null
        - `role_basis`: string
        - `canonical`: boolean
        - `detail`: string
    - `unreadable`
      - `[]`: <empty>
    - `undetermined`
      - `discovered_papers`
        - `[]`
          - `<scalar>`: string
  - `exit_code`: number
  - `state`: string
  - `events`: number
  - `conflicts`: number
  - `batch_index`: number
  - `decision_count`: number
  - `output_count`: number
- `status`: string

## `golden_selection.json`

- `schema`: string
- `source_workspace`: string
- `rule`: string
- `note`: string
- `records`
  - `[]`
    - `workspace_id`: string
    - `stratum`: string

## `INDEX.md`

Filename observed; contents not examined.

## `intent.json`

- `protocol_id`: string
- `genesis_timestamp`: string
- `project_slug`: string
- `playbook_type`: string
- `title`: string
- `lead_researcher`: string
- `target_venue_type`: string
- `primary_paradigm`: string
- `timeline_weeks`: number
- `unit_of_analysis`: string
- `trustworthiness_framework`: string
- `epistemological_rationale`: string
- `research_questions`
  - `[]`
    - `text`: string
    - `target_facet`: string
    - `synthesis_type`: string
    - `required_evidence_type`: string
- `core_concepts`
  - `[]`
    - `concept`: string
    - `synonyms`
      - `[]`
        - `<scalar>`: string
    - `boolean_operator`: string
- `target_databases`
  - `[]`
    - `<scalar>`: string
- `start_year`: number
- `end_year`: number
- `languages`
  - `[]`
    - `<scalar>`: string
- `open_access_preferred`: boolean
- `pool_min`: number
- `pool_max`: number
- `two_tier_screening`: boolean
- `inclusion_criteria`
  - `[]`
    - `criterion`: string
    - `maps_to_rqs`
      - `[]`
        - `<scalar>`: string
- `exclusion_criteria`
  - `[]`
    - `criterion`: string
    - `maps_to_rqs`
      - `[]`
        - `<scalar>`: string
    - `reason_category`: string
- `matrix_dimensions`
  - `[]`
    - `id`: string
    - `name`: string
    - `description`: string
    - `required`: boolean
    - `fallback_value`: string
- `retraction_check_required`: boolean
- `coi_and_funding_audit_required`: boolean
- `reproducibility_das_cas_check`: boolean
- `minimum_trust_score_threshold`: number

## `literature/conflicts.json`

- `[]`: <empty>

## `literature/excluded.json`

- `[]`
  - `title`: string
  - `year`: number
  - `provider`: string
  - `provider_id`: string
  - `external_ids`
    - `doi`: string
    - `arxiv_id`: null
    - `pubmed_id`: null
    - `openalex_id`: null
    - `s2_id`: null
  - `abstract`: string
  - `authors`
    - `[]`: <empty>
  - `venue`: null
  - `url`: null
  - `workspace_id`: string
  - `sources`
    - `[]`
      - `provider`: string
      - `id`: string
  - `oa_locations`
    - `[]`: <empty>
  - `citations_count`: null
  - `references_count`: null
  - `citation_intents`
    - `[]`: <empty>
  - `mesh_terms`
    - `[]`: <empty>
  - `tldr`: null
  - `topics`: null
  - `query_id`: null
  - `retrieved_at`: null
  - `cluster_id`: null
  - `raw_data`: null
  - `screening`
    - `workspace_id`: string
    - `decision`: string
    - `confidence`: null
    - `screening_reasoning`: string
    - `matched_inclusion_criteria`
      - `[]`: <empty>
    - `violated_exclusion_criteria`
      - `[]`: mixed
    - `relevant_rqs`
      - `[]`: <empty>
    - `document_title`: string
    - `doi`: string
    - `method`: null
    - `screener_id`: null
    - `model_id`: null
    - `prompt_version`: null

## `literature/included.json`

- `[]`
  - `title`: string
  - `year`: number
  - `provider`: string
  - `provider_id`: string
  - `external_ids`
    - `doi`: string
    - `arxiv_id`: null
    - `pubmed_id`: null
    - `openalex_id`: null
    - `s2_id`: null
  - `abstract`: string
  - `authors`
    - `[]`: <empty>
  - `venue`: null
  - `url`: null
  - `workspace_id`: string
  - `sources`
    - `[]`
      - `provider`: string
      - `id`: string
  - `oa_locations`
    - `[]`: <empty>
  - `citations_count`: null
  - `references_count`: null
  - `citation_intents`
    - `[]`: <empty>
  - `mesh_terms`
    - `[]`: <empty>
  - `tldr`: null
  - `topics`: null
  - `query_id`: null
  - `retrieved_at`: null
  - `cluster_id`: null
  - `raw_data`: null
  - `screening`
    - `workspace_id`: string
    - `decision`: string
    - `confidence`: null
    - `screening_reasoning`: string
    - `matched_inclusion_criteria`
      - `[]`: <empty>
    - `violated_exclusion_criteria`
      - `[]`: <empty>
    - `relevant_rqs`
      - `[]`: <empty>
    - `document_title`: string
    - `doi`: string
    - `method`: null
    - `screener_id`: null
    - `model_id`: null
    - `prompt_version`: null

## `literature/prisma_report.json`

- `total_identified`: number
- `duplicates_removed`: number
- `records_screened`: number
- `records_excluded`: number
- `records_included`: number
- `conflicts_flagged`: number
- `exclusion_reasons_breakdown`
  - `EXC-03`: number
  - `FAILS-INC-01`: number
  - `EXC-02`: number
  - `EXC-01`: number
- `records_unclear`: number

## `literature/prisma_screening_report.md`

Filename observed; contents not examined.

## `literature/screening/approvals/batch_001_approval.json`

- `approval`
  - `approved_at`: string
  - `binding`
    - `batch_id`: string
    - `corpus_fingerprint`: string
    - `policy_version`: string
    - `protocol_fingerprint`: string
    - `recommendation_revision`: number
    - `run_id`: string
    - `workspace_id`: string
  - `final_decision_sha256`: string
  - `operator_identity`: string
  - `recommendation_sha256`: string
  - `schema`: string
- `policy_version`: string
- `schema`: string
- `staged_at`: string

## `literature/screening/approvals/batch_002_approval.json`

- `approval`
  - `approved_at`: string
  - `binding`
    - `batch_id`: string
    - `corpus_fingerprint`: string
    - `policy_version`: string
    - `protocol_fingerprint`: string
    - `recommendation_revision`: number
    - `run_id`: string
    - `workspace_id`: string
  - `final_decision_sha256`: string
  - `operator_identity`: string
  - `recommendation_sha256`: string
  - `schema`: string
- `policy_version`: string
- `schema`: string
- `staged_at`: string

## `literature/screening/batch_001.json`

- `batch_index`: number
- `total_batches`: number
- `batch_size`: number
- `status`: string
- `artifact_id`: string
- `binding`
  - `screening_run_id`: string
  - `protocol_fingerprint`: string
  - `corpus_fingerprint`: string
  - `criteria_renderer_version`: string
  - `dedup_configuration_hash`: string
  - `preparation_run_id`: string
- `protocol`
  - `title`: string
  - `research_questions`
    - `[]`
      - `id`: string
      - `text`: string
      - `target_facet`: string
      - `synthesis_type`: string
      - `required_evidence_type`: string
  - `screening_criteria`
    - `inclusion`
      - `[]`
        - `id`: string
        - `criterion`: string
        - `maps_to_rqs`
          - `[]`
            - `<scalar>`: string
        - `reason_category`: null
    - `exclusion`
      - `[]`
        - `id`: string
        - `criterion`: string
        - `maps_to_rqs`
          - `[]`
            - `<scalar>`: string
        - `reason_category`: string
    - `two_tier_screening`: boolean
- `papers`
  - `[]`
    - `workspace_id`: string
    - `title`: string
    - `year`: number
    - `abstract`: string
    - `venue`: null
    - `doi`: string
- `agent_instructions`: string

## `literature/screening/batch_001_decisions.json`

- `batch`: number
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `decisions`
  - `[]`
    - `criteria`
      - `[]`
        - `answer`: string
        - `id`: string
    - `decided_at`: string
    - `decision`: string
    - `event_id`: string
    - `method`: string
    - `parent_decision_ids`
      - `[]`: <empty>
    - `screener_id`: string
    - `screening_reasoning`: string
    - `workspace_id`: string
    - `reason_code`: string
    - `violated_exclusion_criteria`
      - `[]`
        - `<scalar>`: string
- `reviewed_by`: string
- `source`: string
- `timestamp`: string

## `literature/screening/batch_002.json`

- `batch_index`: number
- `total_batches`: number
- `batch_size`: number
- `status`: string
- `artifact_id`: string
- `binding`
  - `screening_run_id`: string
  - `protocol_fingerprint`: string
  - `corpus_fingerprint`: string
  - `criteria_renderer_version`: string
  - `dedup_configuration_hash`: string
  - `preparation_run_id`: string
- `protocol`
  - `title`: string
  - `research_questions`
    - `[]`
      - `id`: string
      - `text`: string
      - `target_facet`: string
      - `synthesis_type`: string
      - `required_evidence_type`: string
  - `screening_criteria`
    - `inclusion`
      - `[]`
        - `id`: string
        - `criterion`: string
        - `maps_to_rqs`
          - `[]`
            - `<scalar>`: string
        - `reason_category`: null
    - `exclusion`
      - `[]`
        - `id`: string
        - `criterion`: string
        - `maps_to_rqs`
          - `[]`
            - `<scalar>`: string
        - `reason_category`: string
    - `two_tier_screening`: boolean
- `papers`
  - `[]`
    - `workspace_id`: string
    - `title`: string
    - `year`: number
    - `abstract`: string
    - `venue`: null
    - `doi`: string
- `agent_instructions`: string

## `literature/screening/batch_002_decisions.json`

- `batch`: number
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `decisions`
  - `[]`
    - `criteria`
      - `[]`
        - `answer`: string
        - `id`: string
    - `decided_at`: string
    - `decision`: string
    - `event_id`: string
    - `method`: string
    - `parent_decision_ids`
      - `[]`: <empty>
    - `screener_id`: string
    - `screening_reasoning`: string
    - `workspace_id`: string
    - `reason_code`: string
    - `violated_exclusion_criteria`
      - `[]`
        - `<scalar>`: string
- `reviewed_by`: string
- `source`: string
- `timestamp`: string

## `literature/screening/events/.lock`

Filename observed; contents not examined.

## `literature/screening/events/researcher_local.jsonl`

Nonempty parsed JSON lines: 30; malformed lines: 0.
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `changed_after_reveal`: boolean
- `criteria`
  - `[]`
    - `answer`: string
    - `id`: string
- `decided_at`: string
- `device`: string
- `event_id`: string
- `method`: string
- `note`: null
- `outcome`: string
- `proposal_shown`: mixed
- `reason_code`: mixed
- `received_at`: string
- `screener_id`: string
- `study_id`: string
- `supersedes`: null
- `token_scope`: string

## `literature/screening/generation.json`

- `approval_fingerprint`: string
- `batch_bindings`
  - `[]`
    - `batch_artifact_id`: string
    - `batch_index`: number
    - `batch_sha256`: string
- `corpus_fingerprint`: string
- `generation_id`: string
- `operator_identity`: string
- `outputs`
  - `conflicts.json`: string
  - `excluded.json`: string
  - `included.json`: string
  - `prisma_report.json`: string
  - `prisma_screening_report.md`: string
- `policy_version`: string
- `protocol_fingerprint`: string
- `published_at`: string
- `run_id`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `supersedes`: null
- `workspace_id`: string

## `literature/screening/generations/GEN-c7fb3a27-RUN-002cd51c9fd83205fbc965cfd62d-ca7ca1f4.c7fa5c1efe9b5f4f.json`

- `approval_fingerprint`: string
- `batch_bindings`
  - `[]`
    - `batch_artifact_id`: string
    - `batch_index`: number
    - `batch_sha256`: string
- `corpus_fingerprint`: string
- `generation_id`: string
- `operator_identity`: string
- `outputs`
  - `conflicts.json`: string
  - `excluded.json`: string
  - `included.json`: string
  - `prisma_report.json`: string
  - `prisma_screening_report.md`: string
- `policy_version`: string
- `protocol_fingerprint`: string
- `published_at`: string
- `run_id`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `supersedes`: null
- `workspace_id`: string

## `literature/screening/legacy/batch_001_decisions.json`

- `batch`: number
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `decisions`
  - `[]`
    - `criteria`
      - `[]`
        - `answer`: string
        - `id`: string
    - `decided_at`: string
    - `decision`: string
    - `event_id`: string
    - `method`: string
    - `parent_decision_ids`
      - `[]`: <empty>
    - `screener_id`: string
    - `screening_reasoning`: string
    - `workspace_id`: string
    - `reason_code`: string
    - `violated_exclusion_criteria`
      - `[]`
        - `<scalar>`: string
- `reviewed_by`: string
- `source`: string
- `timestamp`: string

## `literature/screening/legacy/batch_002_decisions.json`

- `batch`: number
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `decisions`
  - `[]`
    - `criteria`
      - `[]`
        - `answer`: string
        - `id`: string
    - `decided_at`: string
    - `decision`: string
    - `event_id`: string
    - `method`: string
    - `parent_decision_ids`
      - `[]`: <empty>
    - `screener_id`: string
    - `screening_reasoning`: string
    - `workspace_id`: string
    - `reason_code`: string
    - `violated_exclusion_criteria`
      - `[]`
        - `<scalar>`: string
- `reviewed_by`: string
- `source`: string
- `timestamp`: string

## `literature/screening/MANIFEST.json`

- `screening_run_id`: string
- `total_papers`: number
- `batch_size`: number
- `total_batches`: number
- `batches`
  - `[]`
    - `batch_index`: number
    - `file`: string
    - `decisions_file`: string
    - `paper_count`: number
    - `status`: string
    - `decision_file_sha256`: string
    - `decisions_artifact_id`: string
    - `batch_artifact_id`: string
    - `batch_sha256`: string

## `literature/screening/operator_context.json`

- `schema`: string
- `operator_identity`: string

## `literature/screening/pairing/batch_001_idempotency.json`

- `entries`
  - `<dynamic-key>`
    - `approval_fingerprint`: string
    - `batch_index`: number
    - `final_decision_sha256`: string
    - `operation`: string
    - `operator_identity`: string
    - `parent_sha256`: string
    - `publication_approval_fingerprint`: null
    - `snapshot_fingerprint`: string
    - `stored_at`: string
    - `superseded`: boolean
- `schema`: string

## `literature/screening/pairing/batch_001_pairing.json`

- `action_binding`
  - `binding`
    - `batch_id`: string
    - `corpus_fingerprint`: string
    - `policy_version`: string
    - `protocol_fingerprint`: string
    - `recommendation_revision`: number
    - `run_id`: string
    - `workspace_id`: string
  - `final_decision_sha256`: string
  - `parent_artifact_id`: string
  - `parent_sha256`: string
  - `recommendation_sha256`: string
- `attempt_cap`: number
- `attempts_used`: number
- `batch_index`: number
- `consumed`: boolean
- `expires_at`: string
- `salted_hash`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `staged_at`: string

## `literature/screening/pairing/batch_002_idempotency.json`

- `entries`
  - `<dynamic-key>`
    - `approval_fingerprint`: string
    - `batch_index`: number
    - `final_decision_sha256`: string
    - `operation`: string
    - `operator_identity`: string
    - `parent_sha256`: string
    - `publication_approval_fingerprint`: string
    - `snapshot_fingerprint`: string
    - `stored_at`: string
    - `superseded`: boolean
- `schema`: string

## `literature/screening/pairing/batch_002_pairing.json`

- `action_binding`
  - `binding`
    - `batch_id`: string
    - `corpus_fingerprint`: string
    - `policy_version`: string
    - `protocol_fingerprint`: string
    - `recommendation_revision`: number
    - `run_id`: string
    - `workspace_id`: string
  - `final_decision_sha256`: string
  - `parent_artifact_id`: string
  - `parent_sha256`: string
  - `recommendation_sha256`: string
- `attempt_cap`: number
- `attempts_used`: number
- `batch_index`: number
- `consumed`: boolean
- `expires_at`: string
- `salted_hash`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `staged_at`: string

## `literature/screening/proposals/proposals.jsonl`

Nonempty parsed JSON lines: 29; malformed lines: 0.
- `batch_binding`
  - `batch_id`: string
  - `batch_sha256`: string
- `batch_id`: string
- `cannot_decide`: boolean
- `cost_estimate`: null
- `created_at`: string
- `derived_outcome`: string
- `driver`: string
- `driver_detail`: null
- `driver_status`: null
- `effort`: null
- `input_sha256`: string
- `model`: string
- `output`
  - `cannot_decide`: boolean
  - `criteria`
    - `[]`
      - `answer`: string
      - `id`: string
      - `evidence`
        - `end`: number
        - `start`: number
        - `text`: string
  - `reasoning`: string
- `prompt_sha256`: string
- `proposal_id`: string
- `protocol_fingerprint`: string
- `reason_code`: mixed
- `request_id`: null
- `rules_version`: string
- `run_id`: null
- `study_id`: string
- `task_id`: string
- `task_version`: string
- `usage`: null
- `validators`
  - `[]`
    - `detail`: string
    - `name`: string
    - `ok`: boolean

## `literature/screening/publication_approval.json`

- `approval`
  - `approved_at`: string
  - `binding`
    - `batch_id`: string
    - `corpus_fingerprint`: string
    - `policy_version`: string
    - `protocol_fingerprint`: string
    - `recommendation_revision`: number
    - `run_id`: string
    - `workspace_id`: string
  - `final_decision_sha256`: string
  - `operator_identity`: string
  - `recommendation_sha256`: string
  - `schema`: string
- `policy_version`: string
- `schema`: string
- `staged_at`: string

## `literature/screening/reveals.jsonl`

Nonempty parsed JSON lines: 29; malformed lines: 0.
- `binding`
  - `batch_id`: string
  - `batch_sha256`: string
  - `protocol_fingerprint`: string
- `proposal_id`: string
- `revealed_at`: string
- `screener_id`: string
- `study_id`: string

## `literature/screening/reviews/batch_001_review.json`

- `approval_fingerprint`: string
- `batch_index`: number
- `binding`
  - `batch_id`: string
  - `corpus_fingerprint`: string
  - `policy_version`: string
  - `protocol_fingerprint`: string
  - `recommendation_revision`: number
  - `run_id`: string
  - `workspace_id`: string
- `final_decision_sha256`: string
- `identity_basis`: string
- `message`: null
- `operator_identity`: string
- `recommendation_sha256`: string
- `reviewed_at`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `source`: string
- `superseded`: boolean
- `superseded_by`: null
- `supersedes`: null

## `literature/screening/reviews/batch_002_review.json`

- `approval_fingerprint`: string
- `batch_index`: number
- `binding`
  - `batch_id`: string
  - `corpus_fingerprint`: string
  - `policy_version`: string
  - `protocol_fingerprint`: string
  - `recommendation_revision`: number
  - `run_id`: string
  - `workspace_id`: string
- `final_decision_sha256`: string
- `identity_basis`: string
- `message`: null
- `operator_identity`: string
- `recommendation_sha256`: string
- `reviewed_at`: string
- `schema`: string
- `snapshot_fingerprint`: string
- `source`: string
- `superseded`: boolean
- `superseded_by`: null
- `supersedes`: null

## `literature/screening/settings.json`

- `blinding`: string
- `mode`: string
- `queue_order`: string
- `sample_audit_size`: null
- `screener_id`: string

## `literature/verified.json`

- `[]`
  - `workspace_id`: string
  - `title`: string
  - `year`: number
  - `provider`: string
  - `provider_id`: string
  - `external_ids`
    - `doi`: string
  - `abstract`: string

## `project.json`

- `<dynamic-key>`: string
- `project_id`: string
- `registered_workspace_id`: string
- `title`: string
- `description`: string
- `created_at`: string
- `updated_at`: string
- `status`: string
- `paradigm`: string
- `research_questions`
  - `[]`
    - `<scalar>`: string
- `keywords`
  - `[]`: <empty>
- `stats`
  - `discovered_papers`: number
  - `verified_papers`: number
  - `downloaded_pdfs`: number
  - `extracted_markdowns`: number
  - `deduped_papers`: number
  - `included_papers`: number
  - `excluded_papers`: number
  - `phase`: string

## `protocol.json`

- `<dynamic-key>`: string
- `protocol_id`: string
- `created_at`: string
- `project_slug`: string
- `playbook_type`: string
- `metadata`
  - `lead_researcher`: string
  - `target_venue_type`: string
  - `timeline_weeks`: number
  - `title`: string
- `epistemology`
  - `primary_paradigm`: string
  - `secondary_paradigm`: null
  - `unit_of_analysis`: string
  - `trustworthiness_framework`: string
  - `epistemological_rationale`: string
  - `incompatible_concepts`
    - `[]`: <empty>
- `research_questions`
  - `[]`
    - `id`: string
    - `text`: string
    - `target_facet`: string
    - `synthesis_type`: string
    - `required_evidence_type`: string
- `search_strategy`
  - `core_concepts`
    - `[]`
      - `concept`: string
      - `synonyms`
        - `[]`
          - `<scalar>`: string
      - `boolean_operator`: string
  - `target_databases`
    - `[]`
      - `<scalar>`: string
  - `date_range`
    - `end_year`: number
    - `start_year`: number
  - `languages`
    - `[]`
      - `<scalar>`: string
  - `open_access_preferred`: boolean
  - `target_candidate_pool_size`
    - `max`: number
    - `min`: number
  - `golden_seeds`
    - `[]`: <empty>
- `screening_criteria`
  - `inclusion`
    - `[]`
      - `id`: string
      - `criterion`: string
      - `maps_to_rqs`
        - `[]`
          - `<scalar>`: string
      - `reason_category`: null
  - `exclusion`
    - `[]`
      - `id`: string
      - `criterion`: string
      - `maps_to_rqs`
        - `[]`
          - `<scalar>`: string
      - `reason_category`: string
  - `two_tier_screening`: boolean
- `matrix_dimensions`
  - `[]`
    - `id`: string
    - `name`: string
    - `description`: string
    - `target_section_category`: null
    - `data_type`: string
    - `required`: boolean
    - `fallback_value`: string
- `verification`
  - `retraction_check_required`: boolean
  - `coi_and_funding_audit_required`: boolean
  - `reproducibility_das_cas_check`: boolean
  - `minimum_trust_score_threshold`: number

## `protocol.sha256`

Filename observed; contents not examined.

## `README.md`

Filename observed; contents not examined.

## `SCREENING_CRITERIA.md`

Filename observed; contents not examined.

## `synthesis/literature_review.md`

Filename observed; contents not examined.

## Coverage

Total observed files: 53. Extensions: `<none>`=1, `.example`=1, `.json`=36, `.jsonl`=4, `.log`=5, `.md`=5, `.sha256`=1

Only this named fixture/run was scanned; no other workspace or ignored database is ruled out.

## Source mapping for observed families

References are repository-relative; line numbers identify relevant implementation entry or operation, not an exhaustive list of all readers. Exact observed field trees above are data observations; schema files govern the corresponding contract artifacts and may allow additional fields.

| Workspace path/family | Writer and reader evidence | Role and write behavior |
|---|---|---|
| `project.json`, `INDEX.md`, `audit/journal.jsonl` | `src/scholar_harness/inception/emit.py:272`, `workspace/manifest.py:30,50,71`, `workspace/audit.py:159,196` | Manifest updated by atomic replacement in workspace helper; journal appended, then manifest/index refreshed separately. Index is a projection. |
| `protocol.json`, `intent.json`, `SCREENING_CRITERIA.md`, `protocol.sha256` | `inception/emit.py:43,331`; protocol reader `screening/batcher.py:193` and typed schema `src/scholar_protocol/schemas/v1/protocol.schema.json` | Protocol/intent are initial input state and binding; replacement archives prior material. Observed hash file content was not inspected. |
| `artifacts/corpus_snapshot/*.json`, `artifacts/screening_batch/*.json`, `artifacts/screening_decisions/*.json`, `audit/artifact_registry.json` | `contracts/acceptance.py:127,232,572-573`; readers `screening/batcher.py:194`, `collector.py:283`, `authority/generations.py:398-400`; schemas `contracts/schemas/v1/{artifact-envelope,corpus-snapshot,screening-batch,screening-decisions}.schema.json` | Accepted envelopes and registry lineage. Acceptance uses staged replacements and rollback logic; registry is mutable, so inspect contract for full immutability conditions. |
| `literature/verified.json` | Writers `pipeline/verification.py:172`, `corpus_accept.py:674-699`, `pipeline/citation_chase.py:1099`; readers `screening/batcher.py:245`, `collector.py:261`, `authority/review.py:643-644` | Mutable input corpus; different routes overwrite it. A corpus snapshot is a separate acceptance boundary. The fixture's observed shape above does not establish all possible record fields. |
| `literature/screening/batch_NNN.json`, `MANIFEST.json` | `screening/batcher.py:191,369,405`; `screening/collector.py:260,401,1164`; `authority/generations.py:398,425` | Batch handoff bound to protocol/corpus, mutable manifest; collector writes status/lineage. |
| `literature/screening/events/<screener>.jsonl`, `reveals.jsonl`, `batch_NNN_decisions.json` | `screening/events.py:209,220,251,415,430,531,693,780,836`; `screening/collector.py:483` | Event and reveal logs plus generated decision projection for event intake; alternate external/legacy decision files exist. Intake locking and idempotency apply within this route. |
| `literature/screening/proposals/proposals.jsonl` | `screening/proposals.py:38,223,252`; `screening/export.py:679` | Append-only draft proposals, separate from accepted human decisions. |
| `literature/screening/reviews/batch_NNN_review.json`, `approvals/batch_NNN_approval.json`, `operator_context.json` | `authority/review.py:145,154,292-297,464,829,928-930`; `console/api/screening_v1.py:465-519` | Review and approval bindings, operator identity. Separate atomic file writes; approval is not equivalent to generation publication. |
| `literature/screening/pairing/batch_NNN_pairing.json`, `batch_NNN_idempotency.json` | `authority/pairing.py:126-151,187-219,264,386-393,416,509,576` | Pairing and idempotency records protected by pairing lock; `_write_record` uses temp replacement. No codes or hashes were reported. |
| `literature/screening/settings.json` | `console/api/screening_v1.py:75-81,401-433`; `screening/export.py:412-413` | Mutable settings, atomic replacement. |
| `literature/screening/publication_approval.json`, `generation.json`, `generations/*.json`; `literature/{included,excluded,conflicts,prisma_report}.json`, `prisma_screening_report.md` | `authority/generations.py:84-102,470,643,691-720,1159`; `screening/collector.py:1197-1279`; `screening/export.py:132,228-243` | Five output projections and digests bound to an approved generation. Generation marker is renamed last; readers recheck currentness and digest. History records generation metadata, not necessarily a copy of every old output. |
| `literature/screening/legacy/*` | Compatibility and preservation path; `screening/events.py:661-680`, `pipeline/coordinator.py:915` | Observed historical decisions; exact original writer and movement require additional tracing. |
| `synthesis/literature_review.md` | `pipeline/synthesis.py:117-118`; coordinator `pipeline/coordinator.py:1035` | Generated downstream prose; filename observed only, not its content or provenance. |
| `.harness-console/jobs/*/stdout.log`, `golden_selection.json` | No source attribution established in this segment. | Observed run/fixture material; do not infer application authority. |

## Additional runtime paths not sampled in this golden run

Source-only paths below were not observed here. Writer/reader and field tracing remains incomplete; consult the first partial report for additional detail and do not infer these files exist in another study.

- Discovery: `literature/{all_raw_search,raw_search}.json` and `literature/search_runs/run_NNN/{raw.json,legs.json,search_report.md}` (`pipeline/discovery.py:490-491,625-679`).
- Dedup/verification: `literature/deduped.json`, `literature/dedup/clusters.json`, `literature/verified_unresolved.json` (`pipeline/deduplication.py:52,81-114,161`; `pipeline/verification.py:169-189`).
- Imports: `literature/raw/ris/sources.json`, `literature/raw/provenance_manifest.json`, staged source bytes (`corpus_accept.py:60-61,316-356,674-699`).
- Screening: `literature/screening/agent_consent.json`, agent run `RUN-*.json`, `recommendations/batch_NNN_recommendation.json`, `deferrals/batch_NNN_deferral.json`, `batch_NNN_decisions_screener2.json`, `_adjudication_resolved_group_*.json`, calibration batch/gold/decisions (`screening/agent_runs.py:60,136`; `screening/worker.py:91`; `authority/review.py:300`; `screening/collector.py:373-374`; `screening/report.py:82-99`). Determine run directory from source before consuming it.
- Citation chase and rounds: `literature/citation_chase/chase_NNN/{raw,edges,new,chase}.json`, `literature/screening_rounds/rounds.json`, `literature/screening_rounds/round_NNN/round.json` plus archived screening and corpus (`pipeline/citation_chase.py:665-700,1099`; `screening/rounds.py:40-43,65,183`).
- Extraction and later stages: `extracted/<slug>.md`, `literature/synthesis_matrix.{json,csv,md}`, `literature/knowledge_graph.{json,html}`, `run-reports/rag-index.jsonl` (`pipeline/extraction.py:147-185`; `scholar_rag/matrix.py:311-324`; `pipeline/graph.py:117`; `pipeline/indexing.py:440`). CSV matrix header is dynamically generated from first row keys. Screening CSV ordered columns are `study_id,decision,reason_code,title,authors,year,venue,doi,url,abstract,generation_id` (`screening/export.py:58-61`); standalone search CSV ordered columns `workspace_id,title,year,provider,doi,arxiv_id,pubmed_id,openalex_id,venue,citations_count` (`scholar_search/export.py:42-56`).

## Limitations

No CSV/TSV or database was present among the 53 files in the scanned golden folder, including hidden files. Consequently no actual database schema was available there. The script has a SQLite read-only immutable schema branch but it was not exercised; immutable mode would omit uncheckpointed WAL. This does not rule out databases elsewhere or ignored files in other workspaces. YAML is not observed in this folder; Markdown, logs, lock and config contents were deliberately not read. Merged JSONL/array keys are a union, not a single ordered record schema; variable object keys were redacted where detected, and field order is first encounter, not a guarantee across all records. `mixed` marks heterogeneous observations; empty collections cannot reveal their children. This is one inventory segment, not the complete end-to-end artifact inventory. More runtime paths, all nested contracts, precise full writer/reader mapping and additional representative stores remain to be traced.
