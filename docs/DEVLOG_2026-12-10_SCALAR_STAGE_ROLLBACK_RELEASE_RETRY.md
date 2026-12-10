# Host scalar Stage failure and Rollback release retry

Date: 2026-12-10

## Regression added

Added `TestPublicHostTransactionScalarStageFailureRollbackReleaseRetriesAtClose` in `host_argument_stage_scalar_nested_ownership_test.go`.

The test models a Host transaction that independently retains an object-bearing scalar Variant during Stage, then returns a Stage error. GoVBA releases its callback-scoped snapshot while the Host copy remains owned by the transaction. The first Host Rollback attempts to release its copy and receives an injected native Release failure. The fixture deliberately keeps the Variant graph attached after that failure; adapter Close then retries the Host-owned release and closes the transaction only after the retry succeeds.

Assertions cover:
- two independent Retain operations (callback snapshot and Host staging copy);
- callback snapshot release after Stage returns an error;
- failed Rollback does not discard the Host-owned Variant graph;
- Close retries and completes the pending native release;
- final Retain/Release balance and exactly one Host Close.

## Validation

This is a new regression test committed as `4d72968`. GitHub Actions runner availability has been unreliable in the current session: recent jobs have failed before runner allocation with `runner_id=0` and empty step arrays. The new test has not been executed locally or in a usable CI runner; no pass is claimed.

## Next

Extend the same failure-injection pattern to StageArray metadata defaults and then cover Close itself failing after successful rollback, including a second Close retry. Preserve the separation between GoVBA callback-snapshot cleanup and Host-owned staged-value cleanup.
