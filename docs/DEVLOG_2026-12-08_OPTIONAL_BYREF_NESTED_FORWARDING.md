# Nested ByRef forwarding from defaulted Optional property parameters

Date: 2026-12-08

## Change

Added `internal/interpreter/property_let_optional_byref_nested_forwarding_test.go`.

The test forwards an Optional Variant ByRef Property Let parameter into a second procedure that also accepts ByRef. It verifies the storage boundary:

- when the accessor parameter is omitted and initialized from its default, nested ByRef mutation changes only the accessor-local default value;
- when the caller supplies a variable, nested ByRef mutation reaches the original caller variable;
- the interpreter's call and execution frames are restored after both calls.

Commit: `4e575b2b0d8e4e69a07b523dde5cdc8c8f155e5c`.

## Validation

Not compiled or executed. Recent Actions runs have failed before exposing any job steps, so source-level test status remains unknown.

## Next

Add equivalent nested forwarding coverage for Property Get and Property Set, then investigate default-expression side-effect order and error-path cleanup.
