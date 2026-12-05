# Duplicate array-element ByRef aliases across nested calls

## Regression coverage

Added `TestDuplicateArrayElementByRefAliasesSurviveNestedForwarding`.

The caller passes the same typed array element twice as two ByRef arguments. An outer procedure forwards both references to an inner procedure. The inner procedure writes through the first alias and then reads/writes through the second. The final value distinguishes live shared storage from two independently captured element snapshots.

## Runtime inspection

`resolveLValue` creates an array-element proxy whose read and write closures resolve the current array value through the original base cell on every access. This is the intended mechanism for keeping array-element writes attached to caller storage across nested ByRef frames. The test adds direct regression coverage for the duplicate-element alias case; no production change is made without a failing runtime reproduction.

## Verification

- Test commit: `17e78679`.
- No local Go test execution was performed; CI verification is pending.
