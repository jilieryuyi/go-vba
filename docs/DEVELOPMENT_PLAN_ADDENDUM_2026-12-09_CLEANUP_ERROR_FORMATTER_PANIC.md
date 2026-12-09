# Development addendum — cleanup error formatter panic safety

Date: 2026-12-09

## Change

Hardened `CleanupDependencyToken.RecordFailure` against error values whose `Error()` method panics.

Cleanup errors can originate in Host adapters. An adapter may return a defective or adversarial error implementation; diagnostic formatting must not be able to interrupt dependency-token bookkeeping. The registry now formats the error behind a local panic boundary and records a stable fallback message when formatting panics.

The cleanup obligation remains pending and retains its original token ID and owner. The failure event is still emitted, and the token remains completable after recovery.

## Regression coverage

Added `TestCleanupDependencyRecordFailureContainsPanickingErrorFormatter`. It verifies:

- A panicking `Error()` formatter does not escape `RecordFailure`.
- The token remains pending under its original owner.
- A `cleanup-failed` event is recorded with a stable fallback diagnostic.
- Registry invariants remain valid.
- The token can subsequently complete normally.

## Validation

Changes committed to `main`. GitHub Actions for the previous batch reported failure, but the available run metadata exposed no steps and the job-log endpoint returned no downloadable log blob. The new commits therefore remain unverified by CI until a usable runner result is available.
