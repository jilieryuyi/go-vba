# 2026-12-08 — Duplicate ByRef aliases through nested Property Let forwarding

## Change

Added `TestPropertyLetNestedForwardingPreservesDuplicateByRefAliasOnResumeNext` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The caller passes the same `sharedIndex` variable into two ByRef index parameters of an indexed Property Let. The property accessor forwards both parameters through a second procedure frame. The inner procedure increments the first alias, increments the second alias, then raises error 783.

The caller handles the error with `On Error Resume Next`, captures Err.Number, and performs a further write. The expected final value 116 distinguishes true shared-cell aliasing (5 -> 6 -> 16 -> 116) from two independent parameter copies. Assertions also cover Err metadata, caller continuation, procedure-frame restoration, and handler-state cleanup.

The captured error variable is explicitly declared under Option Explicit.

## Commits

- Initial regression: `b68735c04c86e1546343b89faa3172706e71549e`
- Explicit declaration correction: `72431ab87facb3a20604635dade4870099043164`

## Validation

No local Go execution was performed. Recent Actions jobs fail before runner assignment (`runner_id: 0`, zero steps); downloaded job logs return 404. This is an unverified source change; no gofmt, focused/full tests, race, vet, or Windows Automation success is claimed.

## Next

Continue auditing argument binding and ByRef proxy ownership for this nested duplicate-alias case. Add corresponding Property Set/object-slot coverage after checking the existing Property Set argument semantics; do not assume Property Let and Set have identical implicit value-parameter rules.
