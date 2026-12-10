# Development status addendum — receipt sync failure reopen retry

Date: 2026-12-11

## Implemented

Added a regression that injects a directory-sync failure after a fenced Applied receipt has been linked into the append-only journal. It then opens a fresh store handle, reads the published terminal receipt, retries the same fenced Save through that new handle, checks that the directory sync is retried, and asserts the journal contains exactly two contiguous versions (Applying and Applied), not a duplicate Applied frame.

The test uses the actual file-backed recovery lease store and epoch-guarded receipt store. The active lease remains held across failure, reopen, and retry.

## Commit

- `4b33112e84695a9fc057fd0b6f43365fd92567af`

## Validation

Not run in this session. Test execution, gofmt, compilation, race detection, vet, and cross-platform validation remain pending.

## Next

Clarify and test platform-specific directory-entry durability. In particular, document that Windows currently reports success from the receipt-directory sync fallback without issuing a directory fsync, and ensure callers can query the actual capability rather than assuming power-loss durability.
