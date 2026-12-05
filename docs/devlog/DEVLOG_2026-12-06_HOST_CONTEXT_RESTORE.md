# Host invocation context restoration regression

## Change

Added `TestHostProcedureRestoresModuleAndInvocationStateAfterReadFailure` to the Host procedure transaction suite.

The test injects a Host ByRef Read error after the invocation has entered the target module context. It verifies:
- The original `currentModule` pointer is restored.
- The Host reentrancy guard is cleared.
- The failing Read is not followed by a Host Write.
- The Host identity and Read callbacks are sampled exactly once.

This protects cleanup on an error return from an adapter callback, not just successful invocation.

## Review notes

Reviewed the current Host call lifecycle:
1. Source argument mapping and signature validation.
2. Host reference identity and transaction descriptor snapshots.
3. Lease acquisition for non-transactional references.
4. Temporary module context installation.
5. Host reads, execution, and write-back.
6. Deferred context restoration and lease release.

The module context restoration defer is installed immediately after switching to the target module, so early returns from subsequent validation/read/execute/write-back paths unwind it.

## Verification

Committed to `main`. No local Go test output or successful CI run is confirmed in this session.
