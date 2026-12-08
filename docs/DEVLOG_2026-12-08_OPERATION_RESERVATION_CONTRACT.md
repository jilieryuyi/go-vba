# 2026-12-08 — recoverable operation reservation contracts

## Changes

Extended `internal/runtime/host_argument_transaction_contract_test.go` with a
reference operation coordinator and transaction wrapper. The fixture uses a
separate operation ledger and atomically reserves an OperationID before it
creates a transaction.

Added coverage for:

- the same OperationID and fingerprint being rejected while an owner is active;
- the same OperationID with a different fingerprint being rejected;
- concurrent duplicate reservation producing only one execution owner;
- completed operations not being executed a second time;
- unknown outcomes remaining non-retryable pending adapter reconciliation.

The conformance document now defines the required ledger states and highlights
an API limitation: `BeginOperation` returns only a transaction and error. It
can reject unsafe retries, but it cannot replay a previous result or expose a
status query by itself. A result-bearing API should not be added until a
concrete recovery contract is designed.

## Commits

- `acab677043a8c8e57a562f9b07135970382d2200` — reference reservation contract tests.
- See the following documentation commit for the adapter contract.

## Validation

No local Go execution was available in this workflow. CI lookup is required;
no gofmt, focused test, full suite, race, vet, or Windows Automation pass is
claimed.

## Next

Design a public operation-status/reconciliation capability that can report
reserved, completed, and unknown states without permitting duplicate execution.
Before adding it, decide how the adapter returns the original terminal result
and how unknown commits are reconciled against the Office Host.
