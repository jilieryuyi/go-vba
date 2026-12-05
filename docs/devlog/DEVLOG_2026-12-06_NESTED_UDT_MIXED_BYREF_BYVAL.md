# 2026-12-06 — Nested UDT mixed ByRef aliases and ByVal snapshot

## Change

Added `TestNestedUDTFieldByRefAliasesRemainLiveBesideByValSnapshot` in `internal/interpreter/udt_nested_field_mixed_byref_byval_test.go`.

The test passes one nested UDT field three times in a single call: twice ByRef and once ByVal. The callee mutates the first ByRef alias, mutates and records the ByVal parameter, then reads and mutates through the second ByRef alias.

Expected observations:
- The two ByRef parameters remain aliases of the same nested field; starting from 2, the final caller field is 6.
- The ByVal parameter is an isolated copy; after adding 100, the callee records 102 without replacing the caller's nested field.

## Scope and evidence

This is focused regression coverage only. No production runtime change is made because no failing runtime reproduction has been observed. No local Go test command was executed in this pass. CI verification is pending and must be based on actual job steps/logs, not workflow conclusion alone.

## Next

1. Verify this focused test on a functioning Go 1.23 runner.
2. Run `go test ./...`, `go test -race ./...`, and `go vet ./...` when actionable CI or local execution is available.
3. Continue mixed alias coverage for nested UDT fields inside UDT arrays and for ByVal UDT snapshots, preserving the distinction between copied values and live l-value references.
