# 2026-12-21 — Nested SAFEARRAY destroy panic recovery

## Incremental plan

- [x] Reuse the existing nested SAFEARRAY lifetime regression instead of adding another test file.
- [x] Change the injected child `SafeArrayDestroy` failure from an HRESULT-only failure to a panic.
- [x] Assert the enclosing resource scope reports `NativeAutomationCallbackPanicError` while retaining the nested VARIANT cleanup obligation.
- [x] Verify a later `scope.Close()` retries the child destroy and VARIANT clear, and a further close is idempotent.
- [ ] Run focused Windows amd64 nested SAFEARRAY lifetime tests on a real runner.
- [ ] Obtain Windows Vet/checkptr, Linux full/race/Vet and Windows amd64/arm64 cross-compile results.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runner-backed validation is outstanding; no test pass is claimed.

The regression now covers panic recovery in the nested destruction path, not only a failing HRESULT. It checks that the nested array remains owned after the panic, cleanup can be retried, and successful cleanup is not repeated.

## CI

- Code commit: `caaffdf1b646ad5dad6c126095ab3a3df84d4f9f`.
- Latest observed Actions runs have remained pending without jobs or were cancelled. Treat this as runner/queue unavailability, not a source failure or a passing test.
