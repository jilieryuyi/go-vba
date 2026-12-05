# Duplicate ByRef argument aliasing

## Regression

Added `TestSameCallerVariablePassedToTwoByRefParametersRemainsAliased`.

The same caller variable is supplied to two ByRef parameters. The callee increments the first parameter and then increments the second. The second read must observe the first write, and the final caller value must include both updates.

## Compatibility invariant

Argument positions are not independent storage locations when they originate from the same caller variable. Invocation binding must preserve alias identity rather than snapshotting each ByRef argument into unrelated temporaries.

## Verification

- Test commit: `e237b2ce`.
- No local Go test execution was performed; CI verification is pending.
