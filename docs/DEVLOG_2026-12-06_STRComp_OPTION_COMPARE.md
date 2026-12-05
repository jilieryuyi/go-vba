# StrComp and active Option Compare — 2026-12-06

## Implementation

Registered the VBA `StrComp` intrinsic in `internal/interpreter/builtin_functions.go`.

- Two-argument calls inherit the active module's `Option Compare`.
- Explicit compare values 0, 1, and 2 select Binary, Text, and Database modes; -1 explicitly requests the module option.
- Binary mode uses ordinal string ordering; Text mode performs case-insensitive comparison and returns -1, 0, or 1.
- Null input propagates Null.
- Database mode returns the existing `ErrUnsupportedCompare` until a host collation provider is available.

The intrinsic is registered as a context closure, so it reads the same active module options already switched/restored by procedure execution.

## Regression coverage

Added tests for explicit Binary/Text modes, ordering in both directions, Null propagation, unsupported Database collation, module-level Text mode inheritance, and restoration of the project-root Binary mode.

## Verification

- Implementation commits: `f1010b0f`, `11d0e14d`.
- Test commits: `816122ca`, `a3b2f4f9`.
- Workflow `47542809662` and its failed-job retry both failed before runner allocation: Go 1.23 and Windows Automation jobs report runner ID 0 and zero steps.
- No local test run is claimed.
