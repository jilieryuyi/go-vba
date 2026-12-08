# Development log — nested UDT ByRef follows parent field replacement

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberNestedUDTByRefTracksParentFieldReplacement`.

The test captures `root.Child.Count` as a Host default-member ByRef argument. While the Host callback is active, it replaces `root.Child` with another UDT value, then writes through the previously captured reference.

The expected storage-path behavior is that the reference remains attached to the caller's assignable location (`root.Child.Count`), rather than retaining a snapshot of the old child UDT object/value. The write therefore updates the replacement child's Count field. The default-member result is also checked independently.

This expectation follows the current interpreter's l-value construction: nested UDT field cells read and write through their parent cell on each access, and their storage identity is represented as a parent storage path plus field segment. The test intentionally exercises this dynamic parent chain at the Host ByRef boundary.

## Commit

- Regression: `da8c61183bbffc3f318a76334ae72aed78695135`.

## Validation

Actions run #16925 was queued when this entry was prepared. No executed test output is available yet. Earlier runs have failed at job setup with `steps=null` and `logs_url=null`; local clone/test remains blocked by unavailable DNS/network. Formatting, compilation, focused/full tests, race, vet, and Windows Automation are not yet verified.

## Next

1. Check run #16925 and inspect real job steps/logs if a runner starts.
2. Add the corresponding nested array-element parent replacement case and procedure-activation unwind coverage.
3. Continue the combined WAL/manifest/receipt recovery path after executable validation is restored.
