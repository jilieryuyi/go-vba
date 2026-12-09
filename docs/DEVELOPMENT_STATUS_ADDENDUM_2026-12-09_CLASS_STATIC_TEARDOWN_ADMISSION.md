# Development addendum — Class Static teardown admission and field ownership

Date: 2026-12-09

## Change

Class procedure Static Environment creation now checks the instance lifecycle before publishing a new scope:

- A disposed instance rejects Static scope creation.
- An instance in ordinary disposal rejects new Static scopes.
- The one permitted teardown execution path, `Class_Terminate`, may still create Static scopes while its termination permit is active.

The admission check uses the instance lifecycle mutex. The Static registry mutex then protects both the registry and the instance `fields` Environment pointer.

During disposal, the fields pointer is snapshotted under the registry mutex, but `Environment.Close()` is called after releasing the mutex. This is deliberate: closing an Environment may execute user/host release callbacks, and holding the registry mutex across those callbacks could deadlock if cleanup re-enters Static registration. On successful close, disposal reacquires the mutex and clears the pointer only if it still refers to the same Environment.

The final disposed-state calculation reads both the registry size and fields pointer under the same mutex. This closes the unsynchronized pointer-read/write window between Static scope creation and field teardown.

## Regression coverage

Added `TestClassInstanceProcedureStaticEnvironmentRejectsExternalTeardownEntry`:

- Ordinary disposal cannot publish a new Static scope.
- The permitted Class_Terminate path can still create one.
- The created scope is explicitly closed and removed in the test.

Together with the previous same-key, distinct-key, and closed-parent tests, the focused coverage now checks lifecycle admission as well as concurrent publication.

## Validation status

The latest known Actions run before this change failed before runner provisioning: both jobs had empty step lists, no runner name, no artifacts, and log downloads returned `BlobNotFound`. This is not evidence that the Go test suite failed, but it also does not validate the changes. Local Go execution is unavailable in this environment; `gofmt`, `go test ./...`, and `go test -race ./...` remain outstanding.

## Next

Audit all reads and writes of `classInstance.fields` to ensure that the new lock discipline is consistent, then add an orchestrated race regression that overlaps first-touch Static creation with disposal and verifies either complete cleanup or an explicit retryable cleanup-pending result.
