# Stable classification for Automation cleanup panics

Date: 2026-12-07

## Change

Added the exported runtime sentinel `ErrAutomationResourceCleanupPanicked`.

The resource cleanup boundary now classifies every recovered panic with this sentinel. When the panic payload implements `error`, the original payload is joined into the returned error so callers can independently use `errors.Is` against both the cleanup-panic category and the original cause. Non-error panic payloads retain their diagnostic text.

This keeps panic recovery retryable while making cleanup failure classification stable for Host Adapters and callers that need to distinguish a native cleanup panic from an ordinary returned error.

## Regression coverage

Added tests for:

- An error-valued panic during scope cleanup: both the sentinel and original cause remain discoverable.
- Failed cleanup remains owned and retryable; a later successful retry completes exactly once.
- A non-error panic payload is also classified with the sentinel and retains a diagnostic message.

## Validation status

The tests are committed but have not been executed locally in this session. The latest observed Actions run before this change failed before runner allocation: both Linux and Windows jobs reported runner ID zero and contained no test steps. A fresh Actions result for this commit is required before claiming test success.


## Follow-up regression: dependency ordering across a panic retry

Added `automation_resources_panic_dependency_retry_test.go`. It exercises a prerequisite whose first cleanup panics and whose retry succeeds, with a dependent resource registered through `OwnAfter`. The first close pass must retain the prerequisite and skip the dependent; the second pass retries the prerequisite before releasing the dependent. The test also verifies that both the panic classification and original error cause remain discoverable.


## Owned COM value regression: panic at a nested leaf

Added `automation_owned_value_panic_retry_test.go` to exercise the full ownership path rather than only the generic resource scope. An adopted VARIANT array contains two owned COM leaves; the second leaf panics on its first Release attempt. The test verifies that the first leaf is not released again, the panic category and original cause remain discoverable, and a later owner Close retries only the failed leaf. A subsequent Close must be idempotent.


## Isolated retry for rejected owned-value replacements

Added `AutomationOwnedValue.RetryPendingCleanup`. A caller can now retry scopes retained after a rejected replacement without closing or disturbing the value currently owned by the cell. The operation serializes against owner close/cleanup, drains pending scopes outside the owner mutex so COM callbacks may re-enter safely, and restores failed scopes for later retries.

Regression coverage verifies repeated failure retention, successful retry idempotence, preservation/usability of the current value, and nil-receiver safety. This is deliberately separate from `Close`, whose responsibility remains releasing the current value plus any pending rejected scopes.


## Concurrent Close request preservation

A concurrency review found that `AutomationOwnedValue.Close` returned immediately whenever another cleanup operation had set `closing`. That is necessary for callback reentrancy (waiting would deadlock), but it could silently lose a genuinely concurrent Close invoked while `RetryPendingCleanup` was running: the active retry would finish without releasing the owner's current value.

Added a deferred close-request flag. Calls arriving during cleanup still return without waiting, but the active cleanup drains the request after its callbacks complete. The same handoff is applied to snapshot-finalization cleanup. Added a channel-coordinated regression that blocks a rejected replacement's pending cleanup, calls Close concurrently, and verifies the currently owned value is released exactly once after the retry completes.


### Re-entrant Close versus concurrent Close distinction

Refined the deferred-close handoff to avoid turning a same-call-stack Release callback re-entry into an immediate recursive retry. A Close arriving while `RetryPendingCleanup` is running and the owner remains active is deferred and drained after the pending cleanup callback returns. A Close re-entering an already-started owner Close (the owner is already marked closed) remains a non-blocking no-op, preserving the existing retry-on-next-explicit-Close contract when Release fails. This distinction is covered by the existing re-entrant cleanup regression plus the new concurrent pending-retry regression.


### Owned reference Write/Close late-cleanup race

Fixed a teardown race in `AutomationOwnedReferenceCell.Write`. Write publishes the replacement before releasing the superseded owner outside the cell mutex. A concurrent Close could therefore drain the pending queue and return before the old owner's Release callback failed and enqueued its cleanup obligation. Write now checks whether the cell has closed after retaining that failed owner; if teardown has already completed its first drain, Write immediately invokes the serialized RetryCleanup path so the late obligation is not stranded. The Write still reports the original cleanup failure even if the immediate retry succeeds, because publication succeeded but the first release attempt did fail.

Added a deterministic regression test that blocks the old owner's Release callback, closes the cell while that callback is in flight, then makes the first Release attempt fail. It verifies the late obligation is retried and both pending queues are empty when the race completes.


### Rejected Write cleanup after cell teardown

Extended the late-cleanup fix to both Write rejection paths. A Write can finish cloning its candidate after the cell has already closed, or can discover a declared-VARTYPE mismatch while teardown races with candidate release. In either case, a failed candidate Release is now retained and, when the cell is already closed, immediately passed through the serialized RetryCleanup path. This prevents rejected candidate owners from being stranded after Close has returned. Added a deterministic test for a Write attempted against an already-closed cell whose candidate Release fails once; the test verifies the immediate retry and empty pending queues.


### StageBatch partial-construction cleanup regression coverage

Added a regression test for a multi-cell StageBatch where the first candidate owner is successfully cloned but a later member fails construction. The earlier clone is configured to fail its first Release attempt. The test verifies that the batch publishes no staged entries, the failed cleanup obligation is retained in the transaction pending queue, RetryCleanup releases it on the next attempt, and both cells retain their original begin-time values. This exercises the all-or-nothing staging guarantee together with cleanup recovery for partially constructed batches.


### Transaction-terminal StageBatch rejection coverage

Added a regression test that rolls back a transaction, then attempts a two-cell StageBatch using candidates whose first Release attempts fail. The test verifies the closed transaction publishes no staged entries, retains both failed candidate cleanup obligations, drains them through RetryCleanup, and leaves both source cells unchanged.
