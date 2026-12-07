# 2026-12-08 — Host Rollback / Close panic aggregation status

- [x] Invoke public VBA procedure with transactional Host ByRef.
- [x] Produce an unhandled VBA execution error after local ByRef mutation.
- [x] Inject Rollback panic and Close panic independently.
- [x] Preserve the primary VBA error and both adapter panic causes.
- [x] Assert structured rollback-failed outcome and lifecycle counts.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commit: `a0dbf31f`. Verification pending.
