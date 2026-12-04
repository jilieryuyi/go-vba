# 2026-12-04 — Aliased ByRef array Erase and reallocation

- Added `TestStandardProcedureAliasedByRefArrayEraseAndReallocate` and `TestStandardProcedureForwardedAliasedByRefArrayEraseAndReallocate`.
- The second test forwards the same array through two ByRef parameters into a nested procedure frame before Erase and reallocation, verifying that alias identity survives both forwarding layers.
- The same caller dynamic array is passed to two ByRef array parameters.
- The procedure executes `Erase` through the first alias, allocates a new non-zero-based range through the second alias, and writes both elements.
- Assertions verify caller-visible lower/upper bounds and element values after the procedure returns. This specifically checks that Erase and subsequent allocation operate on the shared caller cell rather than a stale per-parameter array snapshot.
- Test commit: `4870a02`.
- No runtime implementation was changed because this commit adds a regression for an adjacent lifecycle transition not previously asserted by the aliased-parameter test.
- Go tests have not been run locally; CI execution and runner logs must be checked before treating this behavior as verified.

## CI status

- Workflow Run `47343867114` completed with conclusion `failure`.
- Job `145078353760` (`Test (Go 1.23)`) returned no `steps` and no `logs_url`; the failure is not diagnostically attributable to compilation, formatting, or test assertions from the available data.
- No local Go toolchain execution was available in this session. `gofmt`, `go test ./...`, and `go vet ./...` remain unverified.
