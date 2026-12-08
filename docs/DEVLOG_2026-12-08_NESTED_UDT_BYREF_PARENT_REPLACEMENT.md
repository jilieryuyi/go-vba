# Development log — nested UDT ByRef parent replacement

Date: 2026-12-08

## Change

Added two Host default-member ByRef regressions:

- `TestHostDefaultMemberNestedUDTByRefTracksParentFieldReplacement` captures `root.Child.Count`, replaces `root.Child` during the Host callback, then writes through the captured reference. The write is expected to update the replacement child's Count field.
- `TestHostDefaultMemberNestedUDTArrayElementByRefTracksParentReplacement` performs the same operation for `root.Child.Values(0)`, covering an array element nested inside the replaced UDT.

These cases exercise the current l-value design in which UDT field cells and array element cells resolve through their parent storage cell at read/write time. The reference is therefore a storage path, not a snapshot of the child value observed during argument capture.

## Commits

- Scalar nested field regression: `da8c61183bbffc3f318a76334ae72aed78695135`.
- Nested array-element regression: `0c3a9b90777f59234d420bbfbff3ad52fb54276b`.

## Validation

Actions run #16925 for the scalar regression failed both Go 1.23 jobs with `steps=null` and `logs_url=null`. No workflow run was returned for the array-element test commit at the time of this entry. Local clone/test remains blocked by unavailable DNS/network. Formatting, compilation, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

1. Obtain an Actions run with actual job steps/logs; do not interpret metadata-only failures as test failures or passes.
2. Extend parent replacement coverage through a VBA procedure activation and verify that cleanup after return does not invalidate the caller's storage path.
3. Resume the combined WAL/manifest/receipt recovery work after executable validation is available.


## Procedure activation forwarding

Added `TestHostDefaultMemberNestedUDTByRefTracksParentReplacementThroughProcedure`. The caller passes `root.Child.Count` ByRef to a VBA procedure; the procedure forwards the parameter to the Host default member. During Host dispatch, the Host replaces `root.Child` and writes through the received reference. The expected result is that the new Child's Count becomes 101 and the Host result (102) is assigned to the caller's result variable.

This extends the parent-storage-path regression across an additional procedure activation boundary. It remains a committed test, not a validated behavior claim, until the Go test suite runs.

Commit: `417e97a56304651f7ea18410b6c4e69008eaa29a`.


## Array-element forwarding through procedure activation

Added `TestHostDefaultMemberNestedUDTArrayElementTracksParentReplacementThroughProcedure`. The caller passes `root.Child.Values(0)` ByRef into a VBA procedure. The procedure forwards the parameter to Host; while Host dispatch is active, it replaces `root.Child` and writes through the received reference. The test checks that the replacement child's array element becomes 101 and that the Host result 103 is assigned.

Commit: `ce779be4bd2dabd1d56f23289892f823fa0cc16c`.
