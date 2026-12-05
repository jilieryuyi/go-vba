# Nested forwarding of duplicate ByRef aliases

## Regression

Added `TestDuplicateByRefAliasesSurviveNestedProcedureForwarding`.

The caller passes one variable to two ByRef parameters of an outer procedure. The outer procedure forwards both parameters to two inner procedures, each mutating one parameter. The second inner procedure must observe the first inner procedure's update because both paths still designate the same caller storage.

## Compatibility invariant

ByRef alias identity must survive every forwarding boundary. A nested call must not turn two aliases of one caller location into independent snapshots or temporary cells.

## Verification

- Test commit: `8220b80c`.
- No local Go test execution was performed; CI verification is pending.
