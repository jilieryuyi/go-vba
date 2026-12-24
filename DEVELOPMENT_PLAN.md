# Development Plan

## Current task: Scripting.Dictionary.Remove backing-array cleanup

- [x] Inspect the failing test and the current Dictionary implementation on `main`.
- [x] Fix removal compaction by shifting entries in place, clearing the old final slot while it is in-bounds, and only then shortening the slice.
- [x] Keep regression coverage in `internal/runtime/dictionary_test.go` alongside the existing Dictionary tests; the existing test covers removing the sole key and removing the final key after another entry.
- [x] Review the updated implementation and regression coverage.

Progress: 4/4 completed (100%).

Verification: the reported panic path is eliminated by construction: the slot is addressed at index `len(d.keys)-1` before the slice is shortened, so no spare-capacity assumption is made. Tests were not executed in this remote-edit workflow. CI results are intentionally ignored as requested.

## Current task: Dir Macintosh vbAlias filtering

- [x] Inspect `startDir`, `dirAttributesMatch`, provider capability checks, and the existing Macintosh alias regression test.
- [x] Correct `vbAlias` filtering so requesting it excludes ordinary non-alias entries while retaining alias entries.
- [x] Extend the existing test in `internal/interpreter/builtin_filesystem_test.go` to verify enumeration ends after the alias; no new test file.
- [x] Review the focused source and test changes.

Progress: 4/4 completed (100%).

Verification: source-level review confirms the alias selector rejects entries without `vbAliasAttr`; the regression test now checks both the first alias result and the absence of ordinary follow-up entries. Go tests were not executed in this remote-edit workflow. CI results are intentionally ignored as requested.

## Current task: Dir enumeration exhaustion test fixture

- [x] Trace the reported extra `file1.txt` result to the shared `testFileSystem.ReadDir` fixture, which returns many fixed entries regardless of its `entries` metadata map.
- [x] Isolate `TestDirRequiresPathnameBeforeStartingOrResumingEnumeration` with the existing `dirAttributeTestFileSystem` wrapper, supplying exactly one directory entry.
- [x] Keep the change in the existing `internal/interpreter/builtin_filesystem_test.go`; no new test file.
- [x] Review the fixture and cursor assertions against the implementation.

Progress: 4/4 completed (100%).

Verification: source inspection confirms the previous fixture supplied additional matching names such as `file1.txt`, so the cursor correctly returned another match instead of exhaustion. The isolated fixture now contains only `alpha.txt`, matching the test's intended precondition. Go tests were not executed in this remote-edit workflow. CI results are intentionally ignored as requested.
