# 2026-12-08 — operation status recovery lookup

## Changes

Added an additive Runtime capability in
`internal/runtime/host_argument_transaction.go`:

- `HostArgumentOperationStatus` with reserved, completed, aborted, and
  outcome-unknown states;
- `HostArgumentOperationRecord` binding OperationID and Fingerprint to the
  returned status;
- `HostArgumentOperationRecoveryCoordinator.LookupOperation`, a read-only
  lookup scoped by domain, OperationID, and Fingerprint.

The reference contract fixture now implements lookup and tests all four
states, wrong-fingerprint rejection, wrong-domain/not-found behavior, and
context cancellation. Lookup does not reserve or execute an operation.

The capability intentionally does not claim result replay. A completed status
does not contain the original VBA return value or ByRef output values. A
future result API must persist and return the complete observable invocation
result atomically and define serialization/version compatibility.

## Commits

- `8e85d95860b52a11be590eabb28fac2533da9366` — Runtime status lookup capability.
- `61f28bc4e604db0e42632daec991a10235b800d1` — reference contract tests.

## Validation

No local Go commands were executed. CI must be inspected before claiming
formatting, compilation, tests, race, vet, or Windows Automation success.

## Next

Wire status lookup into a public recovery/query surface without causing
execution. Then design a complete result envelope covering function return
values and ByRef outputs before offering automatic replay.
