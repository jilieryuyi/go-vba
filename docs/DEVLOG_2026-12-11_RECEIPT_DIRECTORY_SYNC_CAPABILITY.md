# Receipt journal directory-sync capability

Date: 2026-12-11

## Change

Added `FileHostArgumentTransactionMutationReceiptStore.DirectorySyncSupported()`.

- Returns false for a nil store.
- Returns false on Windows, where `syncHostArgumentTransactionReceiptDirectory` currently uses the portable no-op fallback.
- Returns true on other builds, where the implementation attempts to open and sync the journal directory.

The method describes the implementation capability, not a guarantee that every mounted filesystem honors directory fsync. Runtime sync errors continue to propagate from Save. Callers must distinguish atomic no-replace visibility from power-loss durability.

Added `TestFileMutationReceiptStoreDirectorySyncCapabilityMatchesPlatformImplementation` to verify the reported value against the current platform implementation and nil receiver behavior.

## Commits

- Implementation: `f891e6097c48f6507ac9d809ae0893a705ee5aa8`
- Test: `b7c2dea5fabd93bbd520f6c4d39c88491a920883`

## Validation

Not run in this session. No gofmt, compile, unit, race, vet, or cross-platform pass is claimed.

## Next

Review whether the Windows fallback should remain best-effort or gain a native directory durability implementation. Until then, surface the capability in integration guidance and avoid describing a successful Save on Windows as power-loss durable.
