"""Regenerate synthetic Inception conformance fixtures using the pinned Python harness."""
import copy
import json
from pathlib import Path
import subprocess

import scholar_harness.inception.genesis as genesis

commit = "a0191cc6b9d2eb39f2739aad7b4b808b745dc45d"
harness = genesis.REPO_ROOT
if subprocess.check_output(["git", "-C", str(harness), "rev-parse", "HEAD"], text=True).strip() != commit:
    raise SystemExit("Wrong Python harness revision")
if subprocess.check_output(["git", "-C", str(harness), "status", "--porcelain", "--", "src"], text=True).strip():
    raise SystemExit("Python harness source must be clean")
out = Path(__file__).resolve().parent
base = dict(
    protocol_id="proto-inception-demo", genesis_timestamp="2026-12-09T00:00:00+00:00",
    project_slug="inception-demo", title="Synthetic evidence <A & B>: café 🌱",
    unit_of_analysis="Published studies", epistemological_rationale="Synthesize the available evidence.",
    research_questions=[dict(text="What tests are reported?", target_facet="evaluation", required_evidence_type="Empirical studies")],
    core_concepts=[dict(concept="model evaluation", synonyms=["benchmarking", "validation"])],
    inclusion_criteria=[dict(criterion="Includes primary evidence", maps_to_rqs=["RQ1"])],
    exclusion_criteria=[dict(criterion="No evaluation result", maps_to_rqs=["RQ1"], reason_category="NO_RESULT")],
)
cases = {
    "systematic": dict(base, playbook_type="PRISMA_SLR"),
    "scoping": dict(base, playbook_type="SCOPING_REVIEW"),
    "rapid": dict(base, playbook_type="RAPID_EVIDENCE"),
}
advanced = copy.deepcopy(cases["systematic"])
advanced.update(primary_paradigm="Interpretivist", start_year=2018, end_year=2025,
                languages=["fr", "ar", "en"], target_databases=["crossref", "openalex"],
                timeline_weeks=8, two_tier_screening=False, open_access_preferred=False,
                minimum_trust_score_threshold=7.25, pool_min=15, pool_max=80,
                golden_seeds=["10.1234/example"], matrix_dimensions=[dict(
                    id="study_design", name="Study design", description="Capture design verbatim", data_type="categorical", required=True)])
advanced["research_questions"].append(dict(text="What limitations?", target_facet="limitations", synthesis_type="Narrative", required_evidence_type="Reported threats"))
cases["advanced"] = advanced

for name, payload in cases.items():
    data = genesis.compile_intent(payload)
    (out / (name + ".intent.json")).write_text(json.dumps(payload, ensure_ascii=True, indent=2) + "\n", encoding="utf-8")
    (out / (name + ".protocol.json")).write_bytes(data["protocol_bytes"])
    (out / (name + ".sha256")).write_text(data["protocol_fingerprint"] + "\n", encoding="ascii")
