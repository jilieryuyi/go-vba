# Development plan addendum — ByRef destination writability preflight

Date: 2026-12-09

- [x] Add an optional read-only write-validator capability to DispatchReference.
- [x] Preflight every unique ByRef destination before the first caller-storage write.
- [x] Reject Environment Const cells before publication.
- [x] Test that an earlier mutable variable remains unchanged when a later destination is Const.
- [x] Add panic containment and validator rejection tests; legacy adapters remain compatible because the capability is optional.
- [x] Add typed conversion failure preflight tests through real Environment cells; retain generic runtime compensation coverage.
- [ ] Audit all variable/proxy mutation and cleanup paths before introducing shared synchronization/revisions.

- [x] Make the optional write validator value-aware and reuse the Environment's pure assignment preparation path.
- [x] Verify value-aware preflight does not invoke proxy writer callbacks.
