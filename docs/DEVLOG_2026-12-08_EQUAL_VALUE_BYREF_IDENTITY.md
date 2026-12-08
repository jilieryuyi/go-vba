# Development log — equal-valued ByRef storage identity

Date: 2026-12-08

## Change

Strengthened `TestHostDefaultMemberNamedByRefAliasesShareCallerStorage` in `internal/interpreter/host_member_test.go`: the third argument now refers to a distinct variable initialized to the same value as the aliased pair.

This prevents the storage-identity assertion from passing merely because the two variables happen to contain different values. The test now distinguishes alias identity from value equality.

## Validation

The latest Actions run remains unavailable for diagnosis: jobs are marked failed, but GitHub provides no job steps and the log endpoint returns 404 (no stored log artifact). No claim of passing tests is made.

## Next

Extend the host default-member reference tests to cover complex l-values with nested receivers and indexed properties, while retaining the single-evaluation guarantee. Then resolve the Actions runner/setup issue so the regression suite can be executed.
