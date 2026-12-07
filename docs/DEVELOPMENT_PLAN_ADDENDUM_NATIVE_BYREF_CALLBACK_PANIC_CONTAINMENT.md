# Development plan addendum — native ByRef callback panic containment

## P10-RC-10: Keep host callback panics inside native dispatch boundaries

**Status:** implementation and Windows regressions committed; execution pending.

### Acceptance criteria

- [x] Native DISPPARAMS input reads use the guarded `DispatchReference.Read` boundary.
- [x] Native DISPPARAMS caller writeback uses the guarded `DispatchReference.Write` boundary.
- [x] Regression tests assert typed panic errors for both directions.
- [ ] Windows/amd64 focused tests pass.
- [ ] Full Go suite, race detector, and vet pass.

Implementation: `internal/runtime/automation_dispatch_windows.go`.
Regression: `internal/runtime/automation_dispatch_windows_test.go`.
