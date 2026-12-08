# 2026-12-08 — Nested duplicate ByRef aliases through Property Set

## Change

Added `TestPropertySetNestedDuplicateByRefIndicesResumeNextKeepsAssignedObjectIsolated` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The caller supplies one Long variable twice as the indexed arguments to a Property Set accessor. Both index formals are ByRef; the accessor forwards them through an additional standard-module procedure, which increments each alias and raises error 784. Caller Resume Next captures the error and continues mutating the same variable.

Expected value 116 verifies shared alias identity across both accessor and forwarding frames. The Property Set assigned-object parameter is explicitly ByVal in this test; the caller's source object identity must remain unchanged after the setter fails. Assertions also cover Err metadata, procedure-frame restoration, and handler-state cleanup.

## Commit

- Regression test: `cbf202405f18ca0fe9cc758df684f8529ea23ea1`

## Validation

No local Go execution was performed. The test is committed but unverified until a Go runner executes it. Recent Actions jobs have failed before runner assignment (`runner_id: 0`, zero steps); no passing test result is claimed.

## Next

Review the full ByRef/property accessor argument-binding matrix for duplicate actuals, parenthesized temporaries, named/reordered arguments, and implicit Property Set values. Then obtain runner-backed validation and fix any failures before expanding into object-slot alias semantics.
