# 2026-12-08 — Named Optional properties with ByRef aliases

## Change

Added regression coverage at the intersection of named omitted Optional index arguments and ByRef storage aliasing for indexed Property Get and Property Let.

## Coverage

- Property Get call `item.Item(row:=, index:=indexValue)`: the omitted row receives its declared default; the later named ByRef index remains aliased to caller storage and its mutation is visible to the caller.
- Property Let assignment `item.Value(index:=) = sourceValue`: the omitted index receives its default while the assignment RHS binds to the implicit final ByRef value parameter; mutation is written back to caller storage.
- Both tests assert that interpreter call/execution frames are restored where applicable.

## Verification

Tests are committed but not executed in a confirmed Go runner in this session. A CI job with no allocated runner and no steps is infrastructure failure, not test evidence.
