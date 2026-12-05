# Nested UDT field ByRef alias forwarding

## Regression

Added `TestDuplicateNestedUDTFieldByRefAliasesSurviveForwarding`.

The test builds a ContainerRecord containing a LeafRecord, then passes the exact same nested field expression (`source.Payload.Value`) twice as ByRef arguments. The outer procedure forwards both aliases to an inner procedure. The inner procedure writes through the first alias and then uses the second alias to observe and update the same field.

This covers the recursive storage-proxy chain created by `resolveUDTFieldParent` and `udtFieldCell`, not just direct variables or array elements.

## Runtime inspection

The UDT field proxy re-reads its parent cell for each access and writes the updated container back through that parent. Nested UDT field proxies therefore compose recursively. No production change is made in this pass without a failing runtime reproduction.

## Verification

- Regression test commit: `0b25e50c`.
- Follow-up syntax correction to the previous array-element test: `538e659b`.
- No local Go test execution was performed; CI verification is pending.
