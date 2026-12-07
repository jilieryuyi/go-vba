# Development plan addendum — mixed interface ByRef cleanup

## P10-RC-06: Mixed VT_UNKNOWN and VT_DISPATCH multi-cell cleanup

**Status:** regression committed; execution pending.

### Acceptance criteria

- [x] One ownership-aware transaction includes a `VT_UNKNOWN` cell and a `VT_DISPATCH` cell.
- [x] Both replacements are staged as one batch.
- [x] Both superseded interface owners independently fail their first Release attempt.
- [x] Commit returns the typed committed-cleanup error and preserves both root causes.
- [x] Both new values are visible at version 1 after cleanup failure.
- [x] Cleanup retry completes both obligations without a second publication.
- [ ] Focused Go 1.23 test passes.
- [ ] Full suite, race detector, and vet pass.
- [ ] Windows/amd64 native Automation matrix passes.

### Evidence

Test: `internal/runtime/automation_owned_reference_mixed_dispatch_unknown_commit_cleanup_test.go`

Devlog: `docs/DEVLOG_2026-12-08_MIXED_DISPATCH_UNKNOWN_COMMIT_CLEANUP.md`

Implementation/test commit: `cd0e43c5`.
