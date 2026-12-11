# GoVBA continuation — Host transaction operation serialization

## Production finding

The public Host transaction bridge already counted active operations so that Close could wait for them, but it did not serialize the operations themselves. A Host Stage callback and Commit/Rollback callback could therefore overlap. The adapter also did not record a successful Commit or Rollback as a terminal outcome, allowing later reads/writes or repeated finalization callbacks.

## Implementation

In `host_argument.go`:

- Added a context-aware operation gate covering each admitted operation from entry through callback-snapshot cleanup. A caller canceled while queued behind another Host callback exits promptly and releases its active-operation accounting.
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
- `TestPublicHostTransactionCommitFailureIsTerminal`
  - verifies a definite Commit failure is terminal and Rollback is rejected;
  - verifies staging and repeated Commit are rejected;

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

Check compatibility with the interpreter transaction scope's Commit/Rollback retry policy and confirm no Host callback legitimately re-enters a transaction operation on the same adapter. Then expand concurrent tests to ReadArray/StageArray and cleanup re-entry.
