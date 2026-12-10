# GoVBA continuation — 2026-12-11

## Refine joined-error precedence without losing HostError compatibility

Follow-up hardening for `runtime.MapError`:

- A known VBA/runtime failure in the first `errors.Join` branch remains the primary operation outcome, even when a later cleanup branch contains a typed `HostError`.
- An unclassified first-branch adapter diagnostic (the generic VBA 440 fallback) does not displace a typed `HostError` in a later branch. Existing HostError metadata discovery remains available.
- The mapped RuntimeError retains the complete original joined tree as its cause, preserving `errors.Is` / `errors.As` access to adapter diagnostics, provider causes, and cleanup HostErrors.

Regression coverage:
- `internal/runtime/errors_wrapped_host_test.go`: known primary VBA error 3 wins over cleanup HostError 440, while cleanup metadata and causes remain discoverable.
- `internal/runtime/errors_wrapped_host_test.go`: an unclassified adapter diagnostic in the first branch does not hide a typed HostError 91.
- Existing wrapped-HostError tests continue to specify preservation of typed HostError metadata and outer adapter causes.
- `internal/interpreter/runtime_errors_test.go`: error 35 and error 3 remain primary over later cleanup HostError 440, including a wrapped join.

## Validation

Changes are committed directly to `main`. No local Go test execution was performed in this session. The previous Actions query returned no workflow runs for the documentation commit, so this work is not reported as passing. Required validation: focused `internal/runtime` and `internal/interpreter` tests, then `go test ./...`, `go test -race ./...`, and the supported Windows Automation build/test matrix.

## Next

Audit cleanup aggregation call sites and document which operation outcomes are authoritative when the first error is unclassified. Avoid broad precedence changes where error ordering is not a documented contract.
