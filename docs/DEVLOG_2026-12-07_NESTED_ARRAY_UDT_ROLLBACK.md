# Nested Array + UDT object-graph rollback — 2026-12-07

Added `internal/interpreter/host_nested_array_udt_rollback_test.go`.

`TestHostNestedArrayUDTPartialCloneRollbackPreservesFailedLeaf` builds an outer array whose default and materialized element are UDT records. Each record contains a Host object and a nested array; the nested array's default and element also contain Host object references.

The sixth acquisition returns a non-nil partial clone together with an error. The test verifies the full traversal order across array defaults, array elements, and sorted UDT fields; rollback then visits every acquired leaf in exact reverse order. One Release fails transiently, but rollback continues through the remaining leaves and retains only the failed leaf for retry during `EvaluationContext.Close`.

It also verifies that a repeated context Close does not issue additional Release calls.

Commit: `3c9bb4aba7fadf53ba27c31f24eac3e48c47eb71`.

Runner-backed validation is pending. The recent Actions runs have reported failed jobs without step metadata or retrievable logs, so their conclusions do not establish that Go tests executed.
