# 2026-12-04 — Property Set ByVal value-expression evaluation

- Added `TestPropertySetByValValueExpressionEvaluatedOnce` in `internal/interpreter/property_set_byval_isolation_test.go` and `TestPropertyLetByValValueExpressionEvaluatedOnce` in `internal/interpreter/property_let_byval_test.go`.
- The tests supply function-call expressions as the final values of Property Set (Object) and Property Let (Long) accessors whose value parameters are declared ByVal.
- Each function increments class state before returning its value. The assertions require the counter to be exactly one, detecting accidental re-evaluation during setter binding.
- The Property Set case also confirms that assigning to the setter's ByVal parameter does not replace the caller's object variable; the Property Let case confirms the setter's local mutation is stored without re-evaluating the source.
- Commits: `2fedb66925430707473598323a71514d05cc46b2` (Property Set) and `d1ef42061a8a72f9758fa6ef37d15fa34bf9b7d6` (Property Let).
- GitHub Actions Run `47347442823` was created for this commit and is currently queued. No Go test result is available yet; do not mark the test as passing.
- Next: inspect the queued run's job allocation and, once a real runner is available, execute gofmt, the targeted interpreter test, `go test ./...`, and `go vet ./...`. Then continue consolidating Property Let/Set argument-binding paths based on executable regression results.
