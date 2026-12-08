# Development log — Host array transaction compensation

Date: 2026-12-08

## Implementation

Added `internal/interpreter/host_array_transaction_rollback_test.go`.

The fixture exposes two independent Host array properties and injects failures by property/write ordinal. The tests run real VBA statements through the interpreter:

- `ReDim obj.A(0 To 2), obj.B(0 To 2)`
- `Erase obj.A, obj.B`

For each operation, the second property write fails. Tests assert the interpreter attempts compensation of the first property in reverse commit order and that the original arrays are restored.

A second group injects a failure during that compensation and asserts both the original commit failure and the rollback failure remain discoverable through `errors.Is`.

## Contract boundary

A Host property setter may mutate external state and then return an error. The current setter contract does not communicate whether that failed call committed. These tests therefore model a setter that fails before mutation and focus on compensating writes that previously returned success. They do not claim the interpreter can infer or repair arbitrary partial mutation inside a failed Host callback.

## Commit

- `a36eda44257e492e136445f54d9248f7df39eba1`

## Validation

GitHub Actions run `48040814927` concluded failure, but both jobs returned `steps=null` and `logs_url=null`. No test execution output is available; this change is not claimed to pass Go tests.
