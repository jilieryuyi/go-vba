# Development log — multi-argument named Host member storage identity

Date: 2026-12-08

## Change

Extended `internal/interpreter/host_member_storage_identity_test.go` with a regression for indexed Host properties that take multiple named index arguments.

The test verifies:
- Member-name matching remains case-insensitive.
- Identical receiver, member, and named index values resolve to the same storage identity.
- Changing either named index value yields a distinct storage identity.
- Changing an argument name yields a distinct storage identity.

This extends the previous single-index coverage and protects the identity key used by Host indexed-property l-values when more than one named index participates.

## Validation

The change is committed. No successful Go test execution is available yet. The previous Actions run failed before runner allocation (runner ID 0 and no steps); this must not be reported as a test result. A real Go 1.23 runner log is still required.

## Commit

- `ab4dcf745cfb2666d16cacb574580a9d3dc01a98` — multi-argument named Host member identity regression.
