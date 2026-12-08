# Development log — indexed Property ByRef identity boundaries

Date: 2026-12-08

## Change

Extended `TestHostDefaultMemberInvocationPreservesAliasedClassIndexedPropertyReferences` in `internal/interpreter/host_member_test.go`.

The Host default member now receives three references:

```vb
result = obj(source.Item(2), source.Item(2), source.Item(3))
```

The regression asserts both sides of the identity contract:

- Repeated references to the same receiver/property/index tuple have the same non-empty identity.
- A reference to a different index on the same receiver/property has a different non-empty identity.
- Sequential ByRef writes still flow through the class Property Let accessor and the final value reflects all writes.

This guards against both false negatives (same slot treated as unrelated) and false positives (different slots accidentally aliased).

## Validation

Committed but not executed. Recent GitHub Actions jobs have failed without step summaries or downloadable logs; no compilation or test pass is claimed.

## Commit

- `6b4a82b570cb5d86cd7ddff76d00a146ef89960b`
