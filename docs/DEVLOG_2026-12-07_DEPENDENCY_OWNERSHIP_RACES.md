# Dependency registration versus ownership mutation races

Date: 2026-12-07

## Change

Added deterministic-outcome stress coverage for the two remaining prerequisite ownership races:

- `OwnAfter` versus `Disown` on the same prerequisite.
- `OwnAfter` versus `TransferTo` on the same prerequisite.

Each test runs 256 synchronized races and asserts exactly one operation wins. If dependency registration wins, the prerequisite remains scope-owned and both cleanup callbacks run exactly once. If Disown wins, registration is rejected and neither callback runs. If TransferTo wins, registration is rejected, the source scope retains no obligation, and the target releases the prerequisite exactly once.

These tests exercise the ownership invariant at the public API boundary rather than relying on internal lock inspection.

## Verification

The regression tests are committed but have not been executed in this environment. GitHub Actions runner allocation has recently failed before any job steps (`runner_id=0`, empty steps); this is not a passing or failing Go test result. Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` when a runner is available.

## Next

- Extend group-transfer tests to race complete dependency-group transfer against OwnAfter on an existing member.
- Add a targeted invariant test that every live dependency edge has both endpoints registered in the same scope after every successful ownership operation.
- Then move from resource lifecycle hardening to adapter-facing ownership contracts and COM/native boundary tests.
