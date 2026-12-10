# Recovery epoch ambiguous directory-sync failure regression

Date: 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_epoch_sync_failure_test.go`.
- Injects a directory-sync failure specifically after the epoch counter has been atomically renamed but before Acquire can publish the lease marker.
- Verifies Acquire fails closed and publishes no lease marker.
- Retries with normal directory syncing and requires epoch 2, proving that the uncertain epoch 1 is not reused after an ambiguous durability error.
- Commit: `9843aac`.
- Validation: not run in this session. No compilation, unit, race, vet, or Windows result is claimed.
- Interpretation: the file can be visible after Rename even when directory Sync reports failure. The safe response is to consume that epoch if visible, never roll back or assume it was not allocated.
- Remaining limitation: an older nonzero snapshot restored externally can still roll the file-local counter backward. Strong rollback detection requires an independent monotonic authority or authenticated external checkpoint.
