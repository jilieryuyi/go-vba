# 2026-12-08 — Host Property Get failure boundary

## Change

Added an interpreter regression test for a Host Property Get that returns an adapter error while the property is supplied as a VBA `ByRef` argument.

The test asserts that:

- The original Property Get error is preserved.
- The getter is invoked exactly once during argument capture.
- Later argument expressions are not evaluated after capture fails.
- No Property Let is performed as a side effect of the failed call.

## Compatibility rationale

A Host property getter is external code and may perform observable work. Argument binding must not retry it merely to validate an already captured ByRef argument. If capture fails, evaluation stops at that argument and the original adapter error remains the primary failure.

## Validation

The test is committed, but execution is not yet verified. The latest GitHub Actions run on `main` failed before creating any job steps (both Linux and Windows jobs reported empty step lists). This is an infrastructure/runner-level failure signal, not evidence that the Go test itself passed or failed.

## Next work

Extend the Host ByRef argument matrix to cover successful and failing getters, later-argument mutations, setter failures, aliasing of the same property, and error identity across the VBA/Host boundary. Then run focused tests, `go test ./...`, race tests, and vet on functioning Go 1.23 Linux and Windows runners.
