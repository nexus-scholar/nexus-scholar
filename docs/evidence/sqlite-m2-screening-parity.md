# M2 screening and adjudication slice

Date: 2026-12-08 (UTC)  
Audited source commit: `a0191cc6b9d2eb39f2739aad7b4b808b745dc45d`

The corpus and batch parity baseline is recorded in
[sqlite-m1-native-parity.md](sqlite-m1-native-parity.md).

## Isolated M2 screening/adjudication slice

The prototype now includes `m2_screening.py` and `test_m2_screening.py`. It loads the native batch binding, records two authorized reviewers' sealed decisions with hashes and audit rows, prevents duplicate mutation, resolves agreement without adjudication, and requires the `adjudicator` role plus rationale for conflicts. Unauthorized adjudication and incomplete conflict resolution fail transactionally. **2 M2 tests passed**; native batch load inserted 2 items; schema diagram: `artifacts/m2-erd.mmd`.

This is fixture-only shadow state, not live authority. Approval, publication, revocation, reveal scheduling, operational identity, and hosted integration remain unimplemented.
