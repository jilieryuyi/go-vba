# 2026-12-08 — Named/reordered duplicate ByRef aliases in nested Property Set

## Change

Added `TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The caller invokes an indexed Property Set using named arguments in reverse order, passing the same caller variable to both ByRef formals. The Property Set body then invokes a forwarding procedure using the reverse named order again. The inner procedure mutates both aliases and raises error 786; caller Resume Next captures the error and continues.

Expected final caller value 116 verifies that named binding and repeated reordering preserve one shared storage location across both procedure frames. Assertions also cover Err metadata, procedure-frame restoration, and handler-state cleanup.

## Commit

- Regression test: `6f8a373f2a75b4d8110ddffda83d7ad8fba0ad76`

## Validation

No local Go execution was performed. The test remains unverified until an allocated runner executes it. Recent Actions jobs have failed before runner assignment (runner_id 0, zero steps); no gofmt, compile, test, race, vet, or Windows Automation pass is claimed.

## Next

Review argument-binding plan/preflight/slot code against the complete regression matrix. Prioritize implementation-level gaps and runner-backed validation over adding more near-duplicate tests.
