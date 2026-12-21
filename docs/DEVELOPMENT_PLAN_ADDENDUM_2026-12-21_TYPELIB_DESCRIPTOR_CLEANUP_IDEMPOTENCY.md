# 2026-12-21 — TypeLib descriptor and attribute cleanup retry idempotency

## Incremental plan

- [x] Audit retained cleanup scopes for `ITypeInfo` descriptor releases and `ITypeLib` attribute releases.
- [x] Extend the existing descriptor retry regression to call `RetryCleanup` again after completion and assert neither descriptor nor owner Release is repeated.
- [x] Extend the existing TypeLib attribute retry regression with the same post-completion idempotency assertion.
- [x] Keep both cases in `internal/runtime/automation_typelib_native_windows_test.go`; add no test file.
- [ ] Run focused Windows amd64 TypeLib descriptor/attribute tests on an actual runner.
- [ ] Recheck Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compilation when Actions provides jobs.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runner-backed validation remains pending; no test pass is claimed.

The tests cover the case where the descriptor/attribute release succeeds but releasing the retained owner COM reference initially panics. After `RetryCleanup` succeeds, another retry must be a no-op: descriptor/attribute release remains at one call and owner Release remains at two attempts (one failure, one success).

## CI

- Code commit: `90fbf891eeff08b4d6df5c35f8401320ef460892`.
- Previous Actions runs have repeatedly been cancelled or left pending with zero jobs. Treat this as runner/queue unavailability, not a code failure or a passing test.
- Keep validation pending until a real Windows runner executes the focused tests and the required matrix.
