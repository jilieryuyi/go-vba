# GoVBA continuation — Host transaction operation serialization

## Production finding

The public Host transaction bridge already counted active operations so that Close could wait for them, but it did not serialize the operations themselves. A Host Stage callback and Commit/Rollback callback could therefore overlap. The adapter also did not record a successful Commit or Rollback as a terminal outcome, allowing later reads/writes or repeated finalization callbacks.

## Implementation

In `host_argument.go`:

- Added a context-aware operation gate covering each admitted operation from entry through callback-snapshot cleanup. A caller canceled while queued behind another Host callback exits promptly and releases its active-operation accounting. Transaction callback contexts carry a private adapter marker; recursive calls using that context are rejected with `ErrHostArgumentTransactionReentrant` rather than deadlocking on the gate.
- Re-check transaction state after acquiring the mutex. This is essential: an operation may have passed the initial admission check while waiting behind a Commit or Rollback.
- Successful Commit and Rollback are terminal.
- Every Commit attempt is terminal, including a definite Commit error: further reads, writes, repeated Commit, and Rollback are rejected. This follows the public Host transaction contract; Commit must not be automatically retried or rolled back.
- A Commit panic/unknown outcome blocks Rollback because publication cannot be assumed absent.
- A failed Rollback may be retried; successful Rollback blocks all further operations.
- Close continues to wait for every admitted operation, including operations queued on the operation mutex.

## Regression coverage

In `host_argument_transaction_lifecycle_test.go`:

- `TestPublicHostTransactionSerializesStageBeforeCommitAndRejectsPostCommitOperations`
  - blocks Stage inside the Host callback;
  - waits until Commit is admitted and queued behind the operation lock before asserting its callback has not entered;
  - verifies Commit does not enter until Stage returns;
  - verifies Stage, Rollback, and repeated Commit are rejected after successful Commit.
- `TestPublicHostTransactionUnknownCommitOutcomeRejectsRollback`: verifies that a panic/unknown publication outcome is terminal and cannot be followed by Rollback.
- `TestPublicHostTransactionCanceledWaiterLeavesOperationQueue`: blocks one Host callback, cancels a second operation while it waits for the gate, and verifies the waiter exits with `context.Canceled` without preventing Close.
- `TestPublicHostTransactionCallbackReentryReturnsError`: recursively invokes Read from the Host Read callback using its supplied context and verifies the adapter returns `ErrHostArgumentTransactionReentrant` instead of deadlocking.
- `TestPublicHostTransactionArrayCallbacksRejectReentry`: covers recursive ReadArray and StageArray calls, ensuring both optional array callbacks use the same re-entry guard.
- `TestPublicHostTransactionCanceledArrayWaiterLeavesOperationQueue`: blocks StageArray, cancels a queued ReadArray, and verifies cancellation releases its active-operation accounting without disturbing the in-flight stage.
- `TestPublicHostTransactionCommitFailureIsTerminal`
  - verifies a definite Commit failure is terminal and Rollback is rejected;
  - verifies staging and repeated Commit are rejected;

In `internal/interpreter/host_argument_lease_context_close_retry_test.go`:

- `TestHostArgumentLeaseReleasePanicIsRetriedDuringContextClose` verifies a panic from a Host lease-release callback is converted to a retryable cleanup error after ByRef writes have committed, the exact release obligation remains owned by `EvaluationContext`, and a later `Close` retries it successfully without repeating the VBA invocation.

The same file also contains `TestHostArgumentLeaseBatchPanicRetryDuringContextCloseReleasesOnlyFailedLocation`: a two-argument invocation commits both ByRef values, one LIFO release callback panics while the other succeeds, and context teardown retries only the still-owned failed lease. This guards against accidentally reacquiring or releasing an already discharged alias/location during batch recovery.

## Validation

No successful Go test execution is claimed in this change. CI must run the focused lifecycle tests and full suite, including race detection:

```sh
gofmt -w host_argument.go host_argument_transaction_lifecycle_test.go
go test ./... -run 'TestPublicHostTransaction(SerializesStageBeforeCommitAndRejectsPostCommitOperations|CommitFailureIsTerminal)'
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Check whether any Host implementation legitimately discards the supplied callback context before re-entering; the marker can only detect propagated contexts. Array callback re-entry and cancellation coverage is now present. Object-reference lease Release callbacks execute synchronously during snapshot cloning/cleanup and do not receive the transaction callback context; the public Host transaction contract now explicitly forbids them from synchronously re-entering the same adapter. Continue auditing the cleanup ledger and test failed Release retries under concurrent Close.
