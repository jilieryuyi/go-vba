# Host adapter panic cleanup regression

## Change

Added `TestHostProcedurePanicRestoresContextAndReleasesLease` to the Host procedure transaction tests.

The test makes a Host ByRef reference panic from `Read()` after the invocation has entered its temporary module context and acquired a Host argument lease. It verifies that:
- The original panic payload propagates unchanged when lease cleanup succeeds.
- The previous `currentModule` is restored.
- The Host invocation reentrancy guard is cleared.
- The acquired lease is released exactly once and is no longer held.

This complements the returned-error regression in the same test file. Together they exercise both ordinary adapter errors and panic unwinding after Host resources have been acquired.

## Lifecycle review

The invocation installs cleanup in nested scopes: the module context restoration defer is registered after the lease cleanup defer, so panic unwinding restores the module context before releasing leases; the outer invocation guard is cleared last. The regression locks down that ordering from observable state.

## Verification

Committed to `main`. No local Go test output or successful CI run is confirmed in this session.
