# 2026-12-08 — Host transaction contract tests

## Added

- Added `internal/runtime/host_argument_transaction_contract_test.go` with a
  minimal reference coordinator/transaction fixture at the public runtime
  boundary.
- Added tests for multi-location atomic publication, optimistic conflict
  detection without partial writes, and Rollback discarding all staged writes.
- Added `docs/HOST_TRANSACTION_CONFORMANCE.md` describing coordinator,
  transaction, concurrency, COM apartment, cleanup, and validation obligations.

## Scope and limitation

The reference fixture tests encode the expected contract and avoid importing
interpreter test helpers into the runtime package. They do not certify a
separate production adapter; each real adapter must run equivalent scenarios
against its own storage implementation.

## Commits

- `256805ec7a62a2c0b04b7f40f751ff10505d4a75` — runtime contract tests.
- `cfff774dbc54948d11733da1abe1205febfdd339` — conformance documentation.

## Verification

No local Go execution was performed. No formatting, focused test, full suite,
race, vet, or Windows native Automation pass is claimed. No push-triggered
workflow run was returned for the test commit at lookup time.

## Next

Add reusable test adapters for array value + metadata atomicity, Begin partial
allocation cleanup, and independent concurrent transactions. Then wire the
contract checklist to a concrete adapter integration package when one exists.
