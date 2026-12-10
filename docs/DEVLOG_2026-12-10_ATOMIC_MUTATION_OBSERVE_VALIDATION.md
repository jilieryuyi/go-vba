# Atomic Host mutation observation validation (2026-12-10)

## Change

The reusable `HostArgumentTransactionAtomicMutationAdapter` now applies the same boundary validation to read-side observation that it already applies before mutation:

- rejects a nil context;
- returns cancellation before entering the Host store;
- validates the operation request;
- validates the mutation payload before asking the Host to observe state.

This keeps malformed or canceled recovery attempts from reaching a Host implementation through the adapter's public `ObserveMutation` method. The validation is intentionally local and does not replace the Host-owned atomic compare/apply contract.

## Regression

Added `TestAtomicMutationAdapterObserveRejectsInvalidInputsBeforeStore`. A spy store verifies nil/canceled contexts and invalid request/payloads produce no Host observation, while a valid request reaches the store exactly once.

## Commits

- `5c0b8d3` — validate atomic mutation observations.
- `37a6893` — add boundary regression coverage.
- `21220d7`, `37cbf51` — normalize Go formatting in the implementation and regression file.

## Validation status

The change is committed. GitHub Actions currently has a repository-level runner/logging problem: run `48566543166` reports both Go 1.23 and Windows Automation jobs failed with `steps=null` and no job log URLs. This is not source-level test output. Do not claim formatting, compilation, tests, race detection, vet, or Windows Automation passed until a usable runner produces evidence.

## Next

1. Run the focused observation-validation test and the full Go 1.23 suite when runner execution is restored.
2. Continue auditing public Host adapter entry points for consistent nil/canceled context and payload validation.
3. Keep production durability claims separate: the concrete Office Host must implement token/epoch validation, idempotency, compare, and side effect in one resource-owned atomic transaction.
