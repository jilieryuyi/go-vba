# Development status addendum — 2026-12-11 fenced receipt journal reopen integration

## Change

Added `TestFileRecoveryLeaseFencedReceiptJournalSurvivesReopen`.

The regression combines the concrete file-backed recovery lease store, the concrete append-only receipt journal, and the epoch-guarded receipt-store adapter. It publishes an Applying receipt and then an Applied receipt under the active lease token/epoch, opens a fresh receipt-store handle against the same directory, and verifies that the terminal state and fencing epoch survive reopen.

This verifies the persistence path end to end across the lease-fencing wrapper and receipt journal. It does not make receipt persistence atomic with an arbitrary external Host mutation; that boundary still requires Host-side fencing.

## Commit

- `b1289ccae2f965faa0479b8c3872475a1b1d9cc0` — integration regression.

## Validation

Not run in this session. No gofmt, compilation, unit-test, race-detector, vet, or platform pass is claimed.

## Next

Inject a receipt-journal directory-sync failure after the no-replace link publishes a frame. Verify that a new store handle can read the published frame and that an idempotent retry completes the durability step without creating a duplicate journal version. Preserve the rule that callers reload after an ambiguous post-publication error.
