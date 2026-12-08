# Development status — dispatch reference lifecycle race coverage

Date: 2026-12-09

## Additional concurrency tests

Added deterministic tests for two lifecycle races:
- `TestAutomationDispatchReferenceSetSerializesWriteBackAgainstDiscard`: when WriteBack has entered a blocked host callback, Discard waits. After WriteBack completes, Discard observes the closed set and cannot change its outcome.
- `TestAutomationDispatchReferenceSetSerializesConcurrentCompensationRetries`: two concurrent retries cannot both publish the same pending restoration. The first retry clears the obligation; the second observes an empty queue.

Together with the prior concurrent WriteBack test, these cover the principal same-set lifecycle conflicts: duplicate publication, discard racing publication, and duplicate compensation.

## Important boundary: distinct sets

The mutex belongs to an individual `AutomationDispatchReferenceSet`. It does not serialize two different sets that refer to the same underlying caller storage, especially when separate adapter wrappers expose that storage. That guarantee must come from adapter-level reference/domain leases or a shared synchronization identity. The runtime must not infer shared storage solely from arbitrary wrapper object identity.

## Validation

No test or race-detector pass is claimed. GitHub Actions has been failing before runner allocation/steps; run focused runtime tests and `go test -race` when a runner can start.

## Commits

- WriteBack/Discard concurrency test: `08e42bb8b672bc5e164e5d282e0451caaf286246`
- Concurrent compensation retry test: `b1652bf5031cae76120976e1c1b63487701fc60c`
- Development plan update: `5b7d5fc053ef8cc3046a476a7900a061b721e36f`
