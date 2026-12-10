# Fenced receipt journal reopen integration

Date: 2026-12-11

- Added `TestFileRecoveryLeaseFencedReceiptJournalSurvivesReopen` to `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.
- The regression uses the concrete file-backed recovery lease store and the concrete append-only receipt journal, wrapped by `hostArgumentTransactionEpochGuardedReceiptStore`.
- It publishes an `Applying` receipt followed by the terminal `Applied` receipt under the active lease token and fencing epoch, opens a fresh receipt-store handle on the same directory, and verifies the terminal receipt and epoch are recovered unchanged.
- This closes the gap between testing lease fencing and testing the actual durable journal in one integration path. It does not prove atomicity with an external Host mutation; the Host adapter must still enforce the fencing token at its mutation boundary.
- Code commit: `b1289ccae2f965faa0479b8c3872475a1b1d9cc0`.
- Validation: not run in this session. Do not claim gofmt, compilation, unit, race, vet, or platform success until a functioning runner executes them.

## Next

Add a crash/reopen boundary test where the receipt journal's directory sync fails after the no-replace link has published a frame. Reopen through a new store handle, verify the frame is visible and checksum-valid, then retry the same guarded Save to complete the durability step without appending a duplicate version. Keep cancellation semantics explicit: once publication occurred, callers must reload before deciding whether to retry.
