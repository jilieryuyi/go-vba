# 2026-12-08 — Reject incompatible aliased COM interface ByRef types

## Regression added

Added `TestBuildNativeDISPPARAMSRejectsAliasedUnknownAndDispatchByRef` to `internal/runtime/automation_dispatch_windows_test.go`.

The same caller storage is deliberately described twice, once as `VT_UNKNOWN|VT_BYREF` and once as `VT_DISPATCH|VT_BYREF`. Both argument orders are covered. The builder must reject the incompatible alias before producing native call parameters, and the partially populated resource scope must remain safe to close.

This pins down an important COM boundary: IUnknown and IDispatch pointers may refer to the same COM identity, but their typed ByRef storage contracts are not interchangeable. The adapter must not merge them into one native slot merely because the caller storage identity matches.

## Commit

- Regression test: `86c7950526a7b1aebf848ff9eedc1ba4648472f4`.

## Verification

No Windows/amd64 test command was run. The new test is committed but remains unverified by execution.

## Follow-up

Inspect the native parameter builder's preflight alias/type validation and add a positive same-type interface alias case that verifies one shared native ByRef cell and exactly-once caller writeback, then run both cases on Windows/amd64.
