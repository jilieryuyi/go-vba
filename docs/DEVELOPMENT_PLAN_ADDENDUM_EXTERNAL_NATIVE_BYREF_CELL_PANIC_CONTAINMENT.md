# Development plan addendum — external native ByRef cell callback boundary

## P10-RC-11: Contain external AutomationReference writes during native synchronization

**Status:** implementation and Windows regression committed; execution pending.

### Acceptance criteria

- [x] External cell publication uses the shared panic-containing write boundary.
- [x] Windows regression verifies typed panic error and operation name.
- [ ] Windows/amd64 focused test passes.
- [ ] Full Go suite, race detector, and vet pass.

Implementation: `internal/runtime/automation_dispatch_windows.go`.
Regression: `internal/runtime/automation_dispatch_windows_test.go`.
