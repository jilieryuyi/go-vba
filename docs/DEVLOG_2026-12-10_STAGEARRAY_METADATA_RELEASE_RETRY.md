# StageArray metadata-default Release retry

Date: 2026-12-10

## Regression added

Added `TestStageArrayMetadataDefaultReleaseFailureRetriesBeforeHostClose` to `host_argument_stage_array_ownership_test.go`.

The test injects a single native Release failure into the first callback-snapshot release. StageArray releases the metadata-default snapshot before the array snapshot, so the injected failure belongs to the metadata default while the independent array snapshot is still released successfully.

Assertions verify:
- Host StageArray runs once;
- the failed metadata snapshot is retained in the adapter's pending Stage cleanup queue;
- the underlying Host transaction Close is not called while that callback lease remains pending;
- a later adapter Close retries and completes the metadata release before invoking Host Close;
- caller-owned source cleanup balances all native Retain/Release operations.

This closes a specific ordering/retry gap for StageArray's second independently acquired snapshot (metadata ElementDefault), rather than only exercising array-value cleanup.

## Commit

- `57719e28031eef4c8da8005e60480e02f1719576` — add metadata-default Release retry regression.

## Validation

The test is committed but has not been executed in a local Go toolchain or a functioning CI runner. Recent Go 1.23 Actions jobs have failed before runner allocation (`runner_id=0`, no steps), so no passing result is claimed.

## Next

Continue public Session-level coverage for StageArray/array ByRef object graphs, especially callback snapshot release failures combined with Host Rollback and repeated Close errors. Then restore actionable CI diagnostics and run focused tests, the full suite, race tests, and vet.
