# Development plan addendum — dispatch ByRef borrowed object lifetime

## P10-RC-07: Do not release borrowed objects during write-back preparation rollback

**Status:** regression and fix committed; execution pending.

### Acceptance criteria

- [x] Reproduce a valid earlier object binding followed by a malformed later cell.
- [x] Verify preparation failure happens before any caller-storage write.
- [x] Verify a borrowed `VT_DISPATCH` wrapper is not closed by preparation rollback.
- [x] Keep the set in Bound state with no compensation obligations so corrected data can be retried.
- [ ] Focused regression passes.
- [ ] Full Go suite, race detector, and vet pass.
- [ ] Windows/amd64 native Automation matrix passes.

### Ownership contract

Only independently acquired COM references may be released by the runtime. A shallow `AutomationReferenceCell.Read` result is a borrowed snapshot; its `VT_UNKNOWN`/`VT_DISPATCH` payload must not be released as if it were owned by the dispatch set.

Test: `internal/runtime/automation_dispatch_reference_borrowed_object_cleanup_test.go`.
Fix: `internal/runtime/automation_dispatch_reference.go`.
