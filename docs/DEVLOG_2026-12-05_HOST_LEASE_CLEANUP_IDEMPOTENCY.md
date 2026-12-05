# 2026-12-05 — Host Lease cleanup idempotency

## Change

- Added `TestAcquireHostArgumentLeasesReleaseIsIdempotentAfterFailure` in the interpreter's Host Lease tests.
- The test injects a release callback error, verifies the first cleanup reports it, and verifies subsequent cleanup calls are harmless and do not invoke the Adapter callback again.
- Confirms the Lease held count returns to zero and the callback trace contains exactly one release.

## Contract clarified

The cleanup closure is at-most-once, not retryable: once a release callback has been attempted, its error is reported on that first call; later cleanup calls do not retry the external operation and return nil. Adapters that need recovery from an unsuccessful release must provide their own explicit recovery/diagnostic mechanism; callers must not assume retry is safe.

## Validation

- Test commit: `d90f6b70c66a40e01924451946e8579e435c912b`.
- Go 1.23 execution remains pending because Actions jobs continue to fail without step/log payloads. No test pass is claimed.
