# Development status addendum — 2026-12-09: context close during class disposal

## Test added

Added `internal/interpreter/context_close_class_disposal_interleave_test.go` with `TestEvaluationContextCloseDuringClassDisposalRetainsInstanceForRetry`.

The test constructs a registered VBA Class Module instance with an Automation field whose Close callback blocks. While explicit `ReleaseObject` owns disposal, another goroutine-equivalent caller invokes `EvaluationContext.Close` synchronously. The context close must report `ErrClassInstanceCleanupPending`, keep the class instance registered, and avoid claiming that the instance is disposed. After the blocked callback resumes, explicit disposal completes and unregisters the instance. A subsequent context Close must then finish successfully.

This verifies the retry boundary between in-flight instance teardown and context-wide teardown. It does not establish general thread safety for concurrent mutation of all EvaluationContext APIs.

## Related coverage

- `class_concurrent_dispose_retry_test.go`: two simultaneous explicit retries of one partially disposed instance; one owns the cleanup callback and the other receives `ErrClassInstanceDisposalInProgress`.
- `class_mutual_reference_cycle_cleanup_test.go`: two-node and three-node object cycles, concurrent root release, and retry after multiple independent cleanup failures.

## CI

The Actions run for the concurrent retry test commit still failed before any runner step was reported. The jobs have empty runner names and empty step arrays and finish almost immediately. Full test and race-detector results remain unavailable until Actions starts a runner.
