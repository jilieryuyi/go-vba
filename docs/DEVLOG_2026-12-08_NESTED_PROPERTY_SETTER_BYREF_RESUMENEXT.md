# 2026-12-08 — Nested Property Let/Set ByRef Resume Next forwarding

## Change

Extended `TestPropertyLetAndSetByRefErrorsFlowThroughCallerResumeNext` so both indexed property setters delegate their ByRef parameters to separate standard-module procedures before mutating and raising their errors.

- Property Let forwards both the index and Variant value ByRef. The intermediate procedure mutates both aliases, then raises error 781.
- Property Set forwards the index and object-valued Variant ByRef. The intermediate procedure mutates the index, assigns Nothing through the object alias, then raises error 782.
- The original caller still uses `On Error Resume Next`, captures each Err.Number, and verifies it reaches the next statement.
- Existing assertions continue to check visible ByRef writes, final Err metadata, restored procedure frames, and cleared handler state.

This adds an extra procedure activation between each property accessor and the failing body. It is a regression expansion; it does not claim a runtime implementation change or full VBA conformance.

## Commit

`113132675f06372c72e1f6a0e198e7886806f1b7`

## Validation

No local Go execution was performed. Recent GitHub Actions jobs continue to fail before runner assignment (`runner_id: 0`, zero steps), so this test remains unverified. Do not claim gofmt, focused tests, full suite, race, vet, or Windows Automation passed.

## Next

Add a companion failure-path case for nested forwarding where one formal is a duplicate alias of the same caller cell, if the existing binding path supports the intended VBA argument form. Also continue investigating why Actions cannot allocate a runner.
