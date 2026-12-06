# 2026-12-07 — Idempotent Host transaction Begin cleanup

## Change

- Hardened `HostArgumentTransactionOperationRequest.Begin` at the public adapter boundary.
- A coordinator callback panic is converted to `ErrInvalidHostArgumentTransaction`; it is not allowed to escape into the VBA caller.
- If idempotent Begin returns both a transaction handle and an error, GoVBA closes the partial handle exactly once before returning the original error.
- If Begin returns a transaction handle paired with an invalid resolution (wrong operation/fingerprint, invalid state, missing/forbidden handle), GoVBA closes the rejected handle before returning the validation error.
- Cleanup errors are joined with the primary Begin/validation error so `errors.Is` can inspect both. A panic from the rejected handle's Close is also contained and joined.
- No fallback to legacy `Begin` is introduced; the operation ID and request fingerprint remain mandatory for recoverable Begin.

## Regression coverage

- Partial handle + Begin error closes once and preserves both Begin and Close errors.
- Terminal resolution + non-nil handle is rejected and the handle is closed once.
- Panic in the idempotent Begin callback is returned as a typed invalid-capability error.

## Verification

- Changes committed directly to `main`.
- GitHub Actions currently reports failure with `runner_id=0` and empty job steps for the latest prior run; this indicates no runner was allocated and does not establish a Go compile/test failure.
- No local Go toolchain is available through this session, so `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` have not been run. Do not treat these commits as verified until those commands execute in a real runner.

## Next

- Add a coordinator conformance suite for duplicate concurrent Begin calls, state replay, and fingerprint mismatch.
- Verify durable adapter implementations persist the operation binding and staged payload atomically; the in-memory registry remains process-local and is not crash recovery.
