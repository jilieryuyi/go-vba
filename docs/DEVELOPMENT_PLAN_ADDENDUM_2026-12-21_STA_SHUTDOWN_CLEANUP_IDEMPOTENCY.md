# 2026-12-21 — STA shutdown cleanup retry idempotency

## Incremental plan

- [x] Audit STA shutdown behavior when apartment-owned event ByRef cleanup fails and admission is reopened.
- [x] Extend the existing `TestNativeAutomationSTACloseKeepsApartmentAliveUntilByRefCleanupSucceeds` regression to call `Close` again after successful shutdown.
- [x] Assert repeated shutdown does not retry completed cleanup, change the pending cleanup count, or increase the release-attempt count.
- [x] Keep coverage in `internal/runtime/automation_apartment_sta_windows_test.go`; no new test file.
- [ ] Run the focused STA Windows tests on a real Windows runner and repair any failures.
- [ ] Obtain runner-backed Windows Vet/checkptr and Linux full/race/Vet plus Windows amd64/arm64 cross-compilation results.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runtime validation remains pending; no test pass is claimed.

The regression now covers the complete lifecycle: a shutdown attempt fails while a retained COM release still fails, the STA remains usable for retry, a later shutdown succeeds, and a further `Close` is a no-op with the ByRef cleanup attempt count unchanged.

## CI

- Code commit: `b5053574da29b9fa066867cad3beb28ff5d7539f`.
- Latest observed Actions runs remain pending with zero jobs or are cancelled. This is runner/queue unavailability, not evidence of a source regression or a passing validation.
