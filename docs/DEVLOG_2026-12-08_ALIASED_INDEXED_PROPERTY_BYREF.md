# Development log — aliased indexed class-property ByRef identity

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberInvocationPreservesAliasedClassIndexedPropertyReferences` to `internal/interpreter/host_member_test.go`.

The test passes the same indexed class Property Get/Let target twice to a Host default member:

```vb
result = obj(source.Item(2), source.Item(2))
```

It verifies:

- Both arguments carry live ByRef references.
- Both references expose the same non-empty `ArgumentReferenceIdentity`.
- Host writes through both references are applied to the same logical indexed property.
- The second write observes the value published by the first write, rather than a stale temporary.

The fixture uses an indexed Property Get/Let pair and the existing Host default-member reference callback.

## Validation

Committed but not executed. GitHub Actions has recently failed before runner allocation with empty job-step lists. No compile or test pass is claimed.

## Commit

- `7d43070e311aa852aff6e37353074c05c2b69d05`


## Follow-up

- Corrected the new fixture's struct-field indentation in `host_member_test.go` (commit `85c1c4924557d11da492d93136a770637193faea`). This is a formatting-only correction; gofmt has not been run.
