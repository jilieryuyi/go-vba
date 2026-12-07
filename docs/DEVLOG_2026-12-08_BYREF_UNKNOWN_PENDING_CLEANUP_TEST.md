# 2026-12-08 — IUnknown ByRef pending cleanup regression

## Coverage added

Added `TestNativeAutomationUnknownByRefCloseDisposesPendingAfterWritebackFailure` to the Windows/amd64 ByRef test suite.

The regression simulates a COM-produced `VT_UNKNOWN*` result and forces caller-storage writeback to fail after the decoded reference has been published to the shared cell. It then closes the ByRef argument and verifies:

- the native pointer cell was cleared when ownership was adopted;
- the decoded wrapper remains reachable as pending state after failed writeback;
- the shared cell contains an independently owned clone;
- abandoning the pending writeback releases both independently owned references;
- the cell returns to a null `VT_UNKNOWN` value; and
- cleanup remains safe when the enclosing scope closes afterward.

The test injects AddRef/Release calls and uses a synthetic vtable, so it does not invoke an actual COM object.

## Commit

- Regression test: `675fa2cb277fe133ec1a4a9fe829ba28db778584`.

## Verification

No Windows/amd64 Go test command was run in this environment. The test is committed but must not be described as passing until a Windows runner executes it.

## Next

Continue auditing IUnknown ByRef success/retry behavior and native interface ownership transfer, then obtain an actual Windows/amd64 build and test result.
