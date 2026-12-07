# 2026-12-07 — Idempotent Host Begin cancellation preflight

## Change

- `HostArgumentTransactionOperationRequest.Begin` now checks `ctx.Err()` after normalizing a nil context and validating the coordinator identity, but before calling the adapter's idempotent Begin method.
- An already-canceled request returns the context error without entering the adapter transaction boundary or allocating adapter-owned transaction resources.
- Cancellation may race with or occur after this preflight. Coordinators remain responsible for honoring the context passed to `BeginHostArgumentTransaction`; the preflight is not a substitute for adapter-side cancellation handling.
- Added `TestHostArgumentTransactionOperationRequestBeginSkipsCanceledContext`, asserting `errors.Is(err, context.Canceled)` and zero adapter Begin calls.

## Commits

- Runtime preflight: `372965bb683089539e48c1485e409b3a69d0a266`
- Regression test: `c5d974e24094cdd819144c60435bc54f19caf633`

## Validation

The change and regression test are committed. No Go command was executed in this session; gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...` remain unverified. Recent Actions runs have repeatedly failed before runner allocation, so no test-pass claim is made.

## Next

- Add deterministic coverage for cancellation occurring while the coordinator is entering Begin, and verify that adapters return promptly without publishing a transaction.
- Continue hardening idempotent Begin result ownership, especially cleanup retry semantics when a rejected transaction handle's Close fails.
