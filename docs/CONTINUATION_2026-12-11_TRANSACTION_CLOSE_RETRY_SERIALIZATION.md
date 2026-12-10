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
