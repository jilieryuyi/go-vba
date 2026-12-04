# 2026-12-04 — Host Property ByRef index references

## Runtime contract

Added `runtime.ArgumentReference`:

- `Read() (Variant, error)`
- `Write(Variant) error`

`runtime.NamedArgument` now has an optional `Reference` field. Host callers can provide both a value snapshot and a reference to their own storage. The reference is used only when the target VBA parameter is declared `ByRef`.

## Interpreter behavior

Property Let and Property Set already share `invokePropertySetter`. Its binding path now calls `hostMemberArgumentWithReference` for each supplied index argument.

For ByRef parameters, the interpreter creates a normal VBA variable cell whose read/write operations delegate to the host reference. This preserves the existing parameter assignment pipeline: type conversion, fixed-length String handling, object/UDT checks, and assignment validation happen before writes are sent back. ByVal continues to receive an isolated value and ignores a supplied reference.

The final assigned Property Let/Set value remains a separate argument and is not made reference-aware by this change.

## Tests

- `TestHostPropertyLetByRefIndexWritesBackToCallerReference`
- `TestHostPropertySetByRefIndexWritesBackToCallerReference`
- `TestHostPropertyByValIndexDoesNotWriteCallerReference`

These assert caller storage writeback for Let and Set, unchanged ByVal storage, and object identity preservation for the Set value.

## Commits

- Runtime reference contract: `d4a93c58e9bbae73d6cf69af98819036bdf7080a`
- Interpreter binding: `d7bc985a6c926be5c9b1453682226135ca057cc4`
- Regression tests: `0ad81ec782512e2785ebca692d4ccdfcb73b0dd2`

## Validation

The Actions run for the test commit failed without job-step details. The job-log endpoint returned 404. No successful test run is claimed.
