# VBA IsMissing intrinsic

## Implementation

Registered the `IsMissing` intrinsic in the interpreter's built-in function table.

The implementation accepts exactly one evaluated Variant and returns True only when its kind is `runtime.MissingKind`. Explicit `Empty`, `Nothing`, scalar values, and other Variant kinds return False. Arity validation follows the existing built-in contract.

## Regression coverage

Added interpreter-level procedure tests using an actual Optional Variant parameter:

- Omitted argument returns True from `IsMissing(value)`.
- Explicit Empty returns False.
- Explicit Nothing returns False.
- Explicit scalar returns False.
- Zero and two arguments are rejected.

This keeps the check at the Variant sentinel boundary; it does not infer omission from a default value or from a null object reference.

## Verification

Source and tests were committed to `main`. No local Go test execution was available in this session, and no successful CI run is confirmed. The new tests must be executed by a working runner before marking the change verified.

## Next

Extend coverage through class instance methods and named arguments, then test failed argument mapping with ByRef caller storage to confirm validation happens before any caller-visible mutation.
