# Optional Variant: Missing, Empty, and Nothing

## Change

Added an interpreter integration regression, `TestOptionalVariantPreservesMissingEmptyAndNothingKinds`, to exercise an Optional Variant through a real VBA procedure call.

The test checks three distinct call forms:

- Omitted argument: `EchoOptional()` must return the internal `MissingKind` sentinel.
- Explicit Empty: `EchoOptional(Empty)` must remain `EmptyKind`.
- Explicit Nothing: `EchoOptional(Nothing)` must remain `NothingKind`.

This guards the semantic boundary between an omitted Optional Variant and explicit values. It also protects the distinction between an uninitialized Variant and an unassigned object reference.

## Implementation assessment

The existing argument planner already maps an omitted Optional Variant placeholder to the corresponding parameter slot, and the value binder uses `runtime.Missing()` for that slot. No runtime behavior change was justified by this focused trace; this batch adds end-to-end regression coverage rather than claiming a production fix.

## Verification

The test was committed to `main`. No Go test command was executed in this session, and no passing CI run is confirmed. The regression remains pending execution on a working Go 1.23 runner.

## Next

- Add IsMissing-compatible behavior and verify it recognizes only the Missing sentinel.
- Cover explicitly supplied Empty and Nothing through named arguments and class methods.
- Exercise invalid named-argument failures with ByRef l-values and verify caller storage and execution context remain unchanged.
