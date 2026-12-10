# Development status addendum — 2026-12-10 concurrent Close contenders

## Change

Added `TestPublicHostTransactionConcurrentCloseRejectsAllContenders` to `host_argument_transaction_lifecycle_test.go`.

The test holds the first Host Close callback in flight, starts eight concurrent Close contenders, and verifies that every contender receives the documented already-in-progress error. It then lets the owner fail and confirms that a later Close can retry successfully. The underlying callback is entered only once during the contended attempt and once during the retry.

This preserves the current non-blocking concurrent-Close contract; it does not change production code.

## Commit

- `aadfcfffdb7b0df6386fe19d4fb6cb5249c9ebf6` — cover multiple concurrent Close contenders.

## CI status

Push workflow run `48491017635` completed with failure for both jobs in approximately three seconds. GitHub's check-runs endpoint confirms both job conclusions, but the job-log endpoint returns `BlobNotFound`; the run also exposes no uploaded artifacts. The failure step and cause therefore remain unknown. No test or race-detector pass is claimed.

## Next

- Restore usable Actions diagnostics (job logs/artifacts) before interpreting the CI failures.
- Continue lifecycle coverage for cleanup retry interactions and panic/error paths.
- Keep concurrent Close behavior unchanged unless the API contract is intentionally revised.
