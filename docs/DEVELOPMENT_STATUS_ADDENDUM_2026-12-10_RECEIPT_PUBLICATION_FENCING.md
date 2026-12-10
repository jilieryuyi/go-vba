# Development status addendum — 2026-12-10 receipt publication fencing

## Change

Added two regression tests for `PublishReceiptWithActiveRecoveryLease`:

- `TestPublishReceiptWithActiveRecoveryLeaseRejectsReleasedOwner` verifies that a released owner's token and epoch cannot publish a receipt, and that the publisher callback is not invoked.
- `TestPublishReceiptWithActiveRecoveryLeasePublishesForCurrentOwner` verifies that a current owner with the matching token and high-water epoch can execute the publication callback.

These tests exercise both sides of the public contract: stale owners fail closed, while a valid active owner is not accidentally rejected.

The implementation keeps the operation recovery gate held while it validates the lease marker, token, epoch high-water value, and invokes the callback. This is the intended serialization boundary preventing a release/replacement race during receipt publication.

## Commit

- `e75bdf5a2b49ff0838e325ee0a5e1b44f2cd4b3c` — receipt publication fencing regression tests.

## Validation

The change is committed to `main`. GitHub Actions currently reports runner allocation failures (`runner_id=0`, zero executed steps) for the recent push runs; compilation and test success are therefore not claimed.

## Next

Add a concurrency regression around receipt publication racing with lease release/replacement, then audit directory identity and durability failure handling in the recovery lease store.
