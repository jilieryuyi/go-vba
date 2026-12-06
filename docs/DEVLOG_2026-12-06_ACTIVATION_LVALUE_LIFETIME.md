# Procedure-activation-scoped indexed l-value cleanup

Date: 2026-12-06

## Change

Persistent indexed l-value snapshots are now owned by the active
`Environment`, rather than always being held until the entire
`EvaluationContext` is closed.

- `Environment` now tracks retained l-value Variant graphs.
- `retainLValueVariantSnapshots` attaches snapshots to `EvaluationContext.Variables`
  when that environment is active; context-level cleanup remains a fallback
  when no live environment is available.
- `Environment.Close` releases its owned variable cells first, then releases
  indexed l-value snapshots in reverse creation order.
- Failed snapshot Release operations remain attached to that Environment and
  are retried by a later `Close`.
- This makes procedure-local indexed proxies activation-scoped automatically,
  because `invokeProcedureDeclaration` installs its activation Environment as
  `EvaluationContext.Variables` before executing the body.

## Regression coverage

- Existing indexed Host l-value tests now assert Environment ownership.
- A new activation-scope test verifies that closing the procedure Environment
  releases its index snapshot while the caller's object remains alive.
- The transient Release failure test now exercises retry directly on the
  activation Environment.

## Verification

Not execution-verified. GitHub Actions runner allocation has been unreliable;
no Go test, race, vet, or Windows Automation pass is claimed.

Required:
- `gofmt -w internal/interpreter/environment.go internal/interpreter/host_member_ownership.go internal/interpreter/host_member_ownership_test.go`
- `go test ./internal/interpreter -run 'IndexedHostLValue' -count=1`
- `go test ./...`
- `go test -race -count=1 ./...`
- `go vet ./...`
- Windows native Automation workflow

## Scope note

This scopes the lifetime of the captured index graphs to the environment that
created the proxy. It does not yet implement a general escape-analysis system
for arbitrary Host-retained ByRef references. Host adapters must not retain
borrowed ByRef references beyond their documented invocation unless a future
explicit lease/retention contract is added.
