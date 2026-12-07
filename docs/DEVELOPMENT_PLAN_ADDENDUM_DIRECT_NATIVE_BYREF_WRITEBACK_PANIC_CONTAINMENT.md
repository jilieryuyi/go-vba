# Development plan addendum — direct native ByRef writeback callback boundary

## P10-RC-12: Contain callbacks installed through NativeAutomationByRefArgument.SetWriteback

**Status:** implementation and Windows regressions committed; execution pending.

### Acceptance criteria

- [x] Single-argument Sync contains direct writeback callback panics.
- [x] Batch SyncByReferences contains direct writeback callback panics.
- [x] Typed error identifies `NativeAutomationByRef.Writeback`.
- [x] All native ByRef writeback call sites use the guard.
- [ ] Windows/amd64 focused tests pass.
- [ ] Full Go suite, race detector, and vet pass.

Implementation: `internal/runtime/automation_byref_windows.go`, `internal/runtime/automation_dispatch_windows.go`.
Tests: `internal/runtime/automation_byref_windows_test.go`.
