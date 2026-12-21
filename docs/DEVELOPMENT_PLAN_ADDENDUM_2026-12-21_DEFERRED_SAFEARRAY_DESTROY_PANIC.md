# 2026-12-21 — Deferred SAFEARRAY destroy panic during reentrant close

## Incremental plan

- [x] Extend the existing reentrant-close regression; keep tests in the existing module file.
- [x] Re-enter `scope.Close()` from `SafeArrayGetElement` while the SAFEARRAY read pin is active.
- [x] Inject a panic in the deferred `SafeArrayDestroy` executed by the final reader.
- [x] Assert the panic is surfaced as `NativeAutomationCallbackPanicError` and the descriptor remains owned/retryable.
- [x] Assert a later scope close destroys the descriptor exactly once successfully and a further close is idempotent.
- [ ] Run the focused Windows amd64 test on a real runner.
- [ ] Obtain Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compile results.

## Progress

Implementation and regression assertions: **5/7 items complete (about 71%)**. Runner-backed validation remains outstanding; no test pass is claimed.

This covers a distinct lifecycle boundary from direct `Close` panic: the destroy callback runs after a reentrant close was deferred by an active native read, and the final reader performs destruction from `releaseRead`. The test verifies panic recovery does not lose the descriptor or strand `closing`/`activeReads` state.

## Commits

- Code: `dd61d7100d37d821d951d4db2d2d666fa99a88dd`.

## CI

Check the latest Actions run for this commit. Pending runs without jobs or cancelled runs indicate runner/queue unavailability; they are not evidence of test success or source failure.
