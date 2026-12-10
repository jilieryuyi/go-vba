# Development status addendum — receipt directory-sync capability

Date: 2026-12-11

## Implemented

- Added `DirectorySyncSupported()` to `FileHostArgumentTransactionMutationReceiptStore`.
- The method reports whether this build attempts an actual directory fsync: false for nil and Windows; true on other platforms.
- Added a platform-aware unit test for the method.

This is a capability indicator, not a filesystem guarantee. On platforms reporting true, actual directory Sync errors are still returned to callers. On Windows, the current helper is a no-op, so successful Save only confirms the helper completed; it does not establish directory-entry power-loss durability.

## Commits

- `f891e6097c48f6507ac9d809ae0893a705ee5aa8`
- `b7c2dea5fabd93bbd520f6c4d39c88491a920883`

## Validation

Not run in this session.

## Next

Decide whether to implement a Windows-specific directory durability primitive or retain the explicit weaker guarantee. Add integration-level exposure so applications can report the effective durability mode to operators.
