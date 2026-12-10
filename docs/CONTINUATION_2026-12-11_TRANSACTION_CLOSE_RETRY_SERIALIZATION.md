# GoVBA continuation — 2026-12-11

## Serialize retries for failed Host transaction Close

The Host ByRef transaction scope can transfer a failed Close obligation to EvaluationContext. The retry callback is documented as stable and idempotent, but its prior implementation checked and updated `closeSucceeded` without synchronization. Concurrent invocations could both enter the adapter's `Close()`, violating the one-retry-at-a-time ownership contract.

Changes:
- Added a per-scope mutex protecting initial Close and retry Close state.
- Retry callbacks now serialize on the same mutex and re-check completion after acquiring it.
- Once one retry succeeds, concurrent or later callbacks return nil without invoking the adapter again.
- This mutex protects callback idempotency only; it does not claim to provide OS-thread/apartment affinity for COM or other thread-affine Hosts. Adapter dispatch remains responsible for that.

Regression:
- `TestHostArgumentTransactionCloseRetrySerializesConcurrentCallbacks` makes the first Close fail, then races two calls to the retained retry callback. It asserts exactly one underlying retry and successful idempotent completion.

Validation:
- Changes committed directly to `main`.
- No local Go tests were executed in this session. GitHub Actions must validate focused interpreter tests, the full Go test suite, and race tests.

Additional regression:
- `TestHostArgumentTransactionClosePanicCanBeRetriedExactlyOnce` verifies a panic from the adapter's initial Close is converted into a retained cleanup failure, the same handle can be retried successfully, and later callbacks do not call Close again.
- Together with the concurrent retry test, this covers both returned-error and panic failure paths for the retained Close obligation.

## Retry-handoff and immutable outcome snapshot regressions

Additional coverage:
- `TestHostArgumentTransactionRetryCallbackAcquisitionWaitsForInFlightRetry` starts a retry that blocks inside the adapter, concurrently requests another retry callback, then lets the first retry succeed. The second request must observe completion and return no callback; the adapter Close count remains exactly two including the initial failure.
- `TestCloseRetryDoesNotChangeFailedRollbackOutcomeOrRepeatTerminalOperation` now explicitly asserts that the already-published `HostArgumentTransactionError.Outcome` remains an immutable snapshot of the original failed Close, even after the separately owned cleanup callback succeeds. The live scope may clear its pending Close error, but it must not rewrite the caller's historical transaction outcome.

## Context admission race for retained transaction cleanup

A lifecycle audit found that `RetainHostArgumentTransactionCleanup` checked atomic Close flags and then appended to the pending queue without sharing the admission mutex used by `sealOperationsForClose`. A caller could therefore pass the checks immediately before Close sealed admission and detach the queue, then append a transaction handle after the drain had already taken its snapshot.

The method now holds `operationMu` across state validation, dependency-token registration, and queue append. Close sealing uses the same mutex, so the transfer is either fully queued before the Close pass begins or rejected after admission is sealed. Added `TestEvaluationContextTransactionCleanupAdmissionSerializesWithCloseSeal` to cover the sealed-state handoff and ensure rejected transfers create neither queue entries nor dependency tokens.

## Active-operation transfer during a competing Close attempt

A follow-up review identified a narrow interaction between the Close claim and operation admission. `Close` sets `closeActive` before acquiring `operationMu`; an already-admitted Host operation can still be unwinding a partially successful Begin and need to transfer its retryable Close callback during that interval. Rejecting solely because `closeActive` is true could leave the callback with no Context owner even though the competing Close must fail its seal while the operation lease is active.

`RetainHostArgumentTransactionCleanup` now permits the transfer when `activeOperations > 0` and admission has not been sealed. It still rejects a reentrant transfer with no active operation, and rejects all transfers after `closingState` is set. The decision is made while holding `operationMu`, the same lock used by Close sealing.

Regression coverage: `TestEvaluationContextAcceptsTransactionCleanupTransferDuringActiveOperationCloseAttempt` verifies the callback is retained during the transient Close claim and executed exactly once by the subsequent Close after the operation finishes.
