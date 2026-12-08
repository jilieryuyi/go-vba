# Development plan addendum — ByRef destination writability preflight

Date: 2026-12-09

- [x] Add an optional read-only write-validator capability to DispatchReference.
- [x] Preflight every unique ByRef destination before the first caller-storage write.
- [x] Reject Environment Const cells before publication.
- [x] Test that an earlier mutable variable remains unchanged when a later destination is Const.
- [ ] Add panic containment and legacy-adapter compatibility tests for the optional validator.
- [ ] Add typed conversion failure and compensation tests through real Environment cells.
- [ ] Audit all variable/proxy mutation and cleanup paths before introducing shared synchronization/revisions.
