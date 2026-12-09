# Failed Context Close proxy sealing — 2026-12-09

## Audit results

### Staged ByRef alias publication

A repository-wide GitHub code-search query for `publishStagedAliasSnapshot` returned no production call-site matches. The helper is currently exercised by its focused tests only. Its new error-returning guard is therefore not yet connected to a production commit path in the searched default-branch source. This is recorded explicitly rather than assuming a caller propagates the error.

### Failed Close and retry

Reviewed `EvaluationContext.ensureOpen` and `EvaluationContext.Close`:
- Close sets `closing=true` before cleanup and keeps it true after a failed pass.
- Close remains callable for retries.
- `ensureOpen` rejects ordinary proxy access while closing when `teardownDepth == 0`.
- `invokeDuringContextTeardown` increments the depth only around lifecycle callbacks and restores it with defer, including errors and panics.
- The context is documented as single-threaded; the temporary teardown allowance is for lifecycle callback execution, not concurrent ordinary use.

## Regression test

Added `TestExternalProxyRemainsSealedBetweenFailedCloseAttempts`:
- injects a one-time Host cleanup failure;
- verifies the first Close leaves the context closing but not closed;
- verifies a retained Host member proxy rejects reads and writes between Close attempts without invoking Host callbacks;
- retries Close successfully;
- verifies the stale proxy remains unusable afterward.

Existing `class_teardown_depth_test.go` covers restoration of teardown depth after callback errors and panics.

## Commits

- 028130be895552b18197bad2c0e0a538b8e4d08e — add failed-Close proxy sealing regression test.

## Verification

Not run locally. The latest Actions observation must be checked after the test commit. Previous Actions jobs terminated with runner_id=0 and zero steps, so those runs did not execute Go tests.

## Next

Continue tracing Host transaction alias publication and commit/rollback state transitions. In particular, do not treat the helper-only staged alias method as evidence that the production transaction path publishes parameter snapshots; locate the actual alias synchronization mechanism and verify its error and revision semantics.


## Latest workflow observation

Run `48196002214` completed with both jobs at `runner_id=0`, zero steps, and failure conclusions. No runner executed the Go tests; this is an infrastructure-level absence of test execution, not evidence of a test assertion failure or a passing test suite.
