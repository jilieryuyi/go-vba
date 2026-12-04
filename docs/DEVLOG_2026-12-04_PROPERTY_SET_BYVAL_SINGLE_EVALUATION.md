# 2026-12-04 — Property Set ByVal value-expression evaluation

- Added `TestPropertySetByValValueExpressionEvaluatedOnce` in `internal/interpreter/property_set_byval_isolation_test.go`.
- The test supplies a function-call expression as the final value of a Property Set whose value parameter is declared ByVal.
- The function increments class state before returning an Object. The assertion requires the counter to be exactly one, detecting accidental re-evaluation of the assignment expression during setter binding.
- The test also confirms that assigning to the setter's ByVal parameter does not replace the caller's object variable.
- Commit: `2fedb66925430707473598323a71514d05cc46b2`.
- GitHub Actions Run `47347442823` was created for this commit and is currently queued. No Go test result is available yet; do not mark the test as passing.
- Next: inspect the queued run's job allocation and, once a real runner is available, execute gofmt, the targeted interpreter test, `go test ./...`, and `go vet ./...`. Then continue consolidating Property Let/Set argument-binding paths based on executable regression results.
