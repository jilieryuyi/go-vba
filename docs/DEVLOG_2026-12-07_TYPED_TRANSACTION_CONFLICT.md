# 2026-12-07 — Typed Host transaction conflict contract

## Scope

This change makes optimistic-concurrency conflicts a stable public API contract for external Host adapters. It does not change the transaction lifecycle or claim that Office COM transactions are implemented.

## Changes

- Exported `govba.ErrHostArgumentTransactionConflict` as the public alias of the runtime sentinel.
- Updated the external Host transaction conformance fixture to wrap this sentinel when its snapshot versions are stale.
- Changed the stale multi-location conflict assertion to use `errors.Is`, rather than matching the human-readable error string.
- Documented the distinction between a definitive transaction conflict and `ErrHostArgumentCommitOutcomeUnknown`.

## Required adapter behavior

A conflict is a definitive failure. The adapter must validate the complete declared snapshot before publishing any staged location, and a conflict must publish none of them. It must return an error wrapping `govba.ErrHostArgumentTransactionConflict`.

Use `govba.ErrHostArgumentCommitOutcomeUnknown` only when the adapter cannot determine whether Commit published. A timeout or transport failure after dispatch is not automatically a definite conflict and must not be retried blindly.

## Validation status

- Regression coverage updated in `host_argument_transaction_external_conformance_test.go`.
- GitHub Actions run for the test commit: pending at the time this note was written.
- No local `go test`, `go test -race`, or `go vet` result is claimed.
