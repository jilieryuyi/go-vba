## 2026-12-06 continuation — With + For Each control-flow regressions

- Added `internal/interpreter/with_foreach_control_test.go`.
- `TestExitForInsideWithForEachStopsEnumerationAndRestoresReceiver` verifies that Exit For inside With terminates the owning For Each, does not enumerate further items, permits following statements to run, and leaves no With receiver on the stack.
- `TestNestedWithInsideForEachResumeNextPreservesBothReceivers` verifies that a fault inside nested With blocks can be handled with Resume Next while both active receivers remain correctly associated with the resumed statement tail across two For Each iterations.
- Expected outcomes: For Each Exit For accumulates 1+2 only and calls the enumerator factory once; nested With recovery updates outer.Value to 3, inner.Value to 13, and handles two errors.
- Commit: `820a3b035b0ea49ed9a88e77b5c3517d5e5faf6c`.
- Verification: not yet executed. The previous workflow retry again failed before runner allocation (runner_id=0, no steps); this is an infrastructure failure, not a test result.

