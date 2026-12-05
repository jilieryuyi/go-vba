# Interface-valued Property Get passed ByRef

## Scope

Exercise the l-value/write-back boundary when an interface-valued Property Get is supplied to a ByRef parameter.

## Regression

- A holder exposes an interface-typed Child Property Get and matching Property Set.
- A helper receives Child ByRef and replaces it with another implementing class.
- After the call, reading the property must return the replacement object.

## Compatibility invariant

A writable property expression passed ByRef must preserve its property location and publish the final reference through its matching setter. The test deliberately uses interface-typed values so the static contract and concrete object identity are both exercised.

## Verification

- Test commit: `aabd5766`.
- No local Go test execution was performed; CI verification is pending.
