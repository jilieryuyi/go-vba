# Development status addendum — 2026-12-09: concurrent class disposal retry

## Implementation

Added `internal/interpreter/class_concurrent_dispose_retry_test.go` with `TestConcurrentRetriesOfPartiallyDisposedClassInstanceAreSerialized`.

The test creates a real interpreter-owned class instance with an Automation resource whose first Close fails. Two goroutines then retry disposal at the same time. The winning caller enters a deliberately blocked resource callback; while it is blocked, the losing caller must return `ErrClassInstanceDisposalInProgress`. Once the callback is released, the winning retry must complete disposal.

The assertions cover:
- The first failed cleanup does not mark the instance disposed.
- Only one concurrent retry enters the resource Close callback.
- The losing caller receives the explicit in-progress sentinel rather than a false success.
- The winning retry completes and the resource receives exactly two Close attempts in total.
- Context shutdown succeeds after the instance is disposed.

## CI diagnosis update

The preceding Actions run `48222713292` still reports both jobs as failed, but the job payloads show:
- `runner_name` is empty;
- each job started and completed within approximately one second;
- each job has an empty `steps` array;
- no artifacts were uploaded.

This is evidence that the jobs are failing before a runner executes workflow steps. It is not evidence of a Go compile/test failure. The workflow definition itself includes formatting, Go tests, race detection (Linux), vet, and diagnostic artifact upload. The root cause appears to be in Actions job scheduling/runner provisioning or repository Actions availability, but cannot be confirmed from the available response data.

## Verification boundary

The new test source was checked with `gofmt -d` in the working container and produced no formatting diff. The full Go test suite and race detector have not been executed in this environment. Do not treat CI as green until Actions starts actual runners and completes the test steps.

## Next work

1. Inspect Actions check annotations / repository Actions availability to identify the pre-runner failure.
2. Add an EvaluationContext.Close interleaving test around a blocked class cleanup callback.
3. Verify failed cycle members remain in the context instance registry until cleanup succeeds, and are unregistered exactly once afterwards.
