# 2026-12-08 — StageBatch panic/re-entry status

- [x] Add a transaction regression that re-enters StageBatch from a rejected candidate's Release callback.
- [x] Replace an existing staged owner while the outer cleanup pass is active.
- [x] Panic after nested StageBatch returns and assert typed panic classification and original cause.
- [x] Assert the displaced owner is deferred and retried in reverse acquisition order.
- [x] Assert Rollback releases the reentrantly staged replacement.
- [ ] Run gofmt and the focused test on Go 1.23.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 native Automation tests.

Commit: `94d7f6c4`. Verification remains pending.
