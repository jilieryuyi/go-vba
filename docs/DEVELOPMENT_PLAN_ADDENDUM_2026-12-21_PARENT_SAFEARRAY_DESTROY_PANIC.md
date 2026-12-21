# 2026-12-21 — Parent SAFEARRAY destroy panic after nested cleanup

## Incremental plan

- [x] Extend the existing nested SAFEARRAY construction/cleanup regression; do not add another test file.
- [x] Let nested descriptor cleanup succeed, then panic once while destroying the parent descriptor.
- [x] Assert the first scope close reports `NativeAutomationCallbackPanicError` and records nested-before-parent cleanup.
- [x] Assert retry attempts only the parent descriptor; the already-cleared nested VARIANT is not cleared again.
- [x] Assert a subsequent close is idempotent.
- [ ] Run the focused Windows amd64 test on a real runner.
- [ ] Obtain Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compile results.

## Progress

Implementation and regression assertions: **5/7 items complete (about 71%)**. Runner-backed validation remains outstanding; no test pass is claimed.

This complements the nested-child destroy panic regression: it covers the opposite failure boundary, where the nested child has already been released successfully but the parent descriptor destruction panics. The test guards against repeating completed child cleanup during a parent-only retry.

## Commits

- Code: `066c9086570fa797166714c701f63e03f751542e`.

## CI

Check the latest Actions run for this commit. Pending runs without jobs or cancelled runs indicate runner/queue unavailability; they are not evidence of either test success or a source failure.
