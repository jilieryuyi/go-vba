# Option Compare isolation across nested module calls — 2026-12-06

## Change

Added `TestOptionCompareIsIsolatedAcrossNestedModuleCalls` to `internal/interpreter/module_namespace_test.go`.

Two standard modules are registered with different module-level options: one uses `Option Compare Text`, the other `Option Compare Binary`. The test checks each module's own case-sensitive/case-insensitive equality and then calls between the modules in both directions. It verifies the callee uses its own option and that returning from the nested call restores the caller's comparison mode. A final project-root comparison checks that the root context retains its original Binary mode.

## Verification

- Test commit: `13c0f5cde9c5cef59c75b537c829f782d19f5769`.
- CI status recorded after workflow inspection.
- Workflow `47542537785` and its failed-job retry both failed before runner allocation: both Go 1.23 jobs report runner ID 0 and zero steps.
- No local test run is claimed.
