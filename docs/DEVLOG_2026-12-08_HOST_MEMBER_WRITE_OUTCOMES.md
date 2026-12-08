# Development log — explicit Host member write outcomes

Date: 2026-12-08

## Problem

A legacy Host Property Let callback returns only `error`. If it changes external storage and then returns an error, the interpreter cannot know whether the current transaction target must be included in compensation.

## Runtime contract

Added optional interfaces:

- `runtime.MemberLetWriterWithOutcome`
- `runtime.IndexedMemberLetWriterWithOutcome`

They return `(committed bool, err error)`. A true committed flag means the supplied value became externally visible even if err is non-nil. False means the callback guarantees no change. When the adapter cannot determine the result, it should return `runtime.ErrHostMemberWriteOutcomeUnknown` with committed=false.

The old interfaces remain valid and unchanged for compatibility.

## Interpreter integration

Ordinary and indexed Host member l-values prefer the outcome-aware interface. A post-publication error is wrapped with the interpreter's committed-assignment marker. Existing ReDim/Erase transaction code then includes the current target in reverse-order compensation rather than compensating only earlier successful targets.

A callback that reports `committed=false` with nil error is rejected as an invalid assignment rather than silently accepting a no-op.

## Tests

Added `internal/interpreter/host_array_transaction_outcome_test.go`. For both ReDim and Erase, the second Host property (B) mutates storage and then returns an error. Tests require compensation order:

`a#1,b#1,b#2,a#2`

and verify both original arrays' bounds and sentinel values are restored.

## Commits

- Runtime contracts: `7e5868ad4a9c4bf886efb951fdf965a1407c3053`
- L-value integration: `8799d02466278d5857b348d1b527c96499a0ebb7`
- Post-publication regression: `cac828e6a42283929722160f0951cf17c5608e24`
- Silent non-commit validation: `fa9d7249145d471eb5633ddd15125ddda2c1da4d`

## Validation

No Go toolchain execution output was available. The changes and tests are committed but not claimed to pass.
