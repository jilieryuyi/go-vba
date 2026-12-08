# P10-18 — Reference-lease retry after Class_Terminate failure

Date: 2026-12-09

## Change

Added `TestClassReferenceLeaseRetriesDisposalWithoutRepeatingTerminate` to exercise the object-reference lease path, not only direct `EvaluationContext.ReleaseObject`.

The test constructs a class whose `Class_Terminate` fails, retains an object reference lease, and closes the lease. It verifies that:

- the last reference decrement is committed exactly once;
- `Class_Terminate` is marked complete even though it returns an error;
- instance resource disposal still completes and the instance is unregistered;
- the lease remains retryable after the callback error;
- retrying the lease close finishes the lease without re-entering `Class_Terminate`;
- the enclosing context can then close cleanly.

This pins down an important distinction: a failed lifecycle callback can be reported to the caller while the underlying object has already been disposed. The lease retry is then an acknowledgement/completion step, not a second decrement or a second termination callback.

## Commit

- Reference lease regression: `7ef6396`

## Verification

The test source was read back from `main`. No workflow run was associated with this commit at the time of inspection, and no local Go test execution is available in this session. Run `gofmt -w internal/interpreter/class_lifecycle_test.go`, `go test ./internal/interpreter`, `go test ./...`, and `go test -race ./...`.
