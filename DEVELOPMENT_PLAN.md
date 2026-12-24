# Development Plan

## Current task: Scripting.Dictionary.Remove backing-array cleanup

- [x] Inspect the failing test and the current Dictionary implementation on `main`.
- [x] Fix removal compaction by shifting entries in place, clearing the old final slot while it is in-bounds, and only then shortening the slice.
- [x] Keep regression coverage in `internal/runtime/dictionary_test.go` alongside the existing Dictionary tests; the existing test covers removing the sole key and removing the final key after another entry.
- [x] Review the updated implementation and regression coverage.

Progress: 4/4 completed (100%).

Verification: the reported panic path is eliminated by construction: the slot is addressed at index `len(d.keys)-1` before the slice is shortened, so no spare-capacity assumption is made. Tests were not executed in this remote-edit workflow. CI results are intentionally ignored as requested.
