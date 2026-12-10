# Receipt directory-sync failure, reopen, and retry

Date: 2026-12-11

## Change

Added `TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion` to `host_argument_transaction_mutation_batch_recovery_receipt_publication_test.go`.

The regression exercises a post-publication ambiguity using the real file-backed lease store and receipt journal:

1. Publish an Applying receipt under the active recovery lease.
2. Inject a directory-sync failure while publishing Applied. The no-replace journal link has already succeeded.
3. Open a fresh receipt-store handle and load the terminal Applied receipt, proving the frame is visible and decodable after reopen.
4. Retry the identical fenced Save through the reopened handle while retaining the same active lease.
5. Assert the idempotent retry performs the second directory sync and does not append another frame.
6. Open a third handle and verify the terminal receipt remains intact; inspect the journal and require exactly versions 1 and 2.

The test verifies the journal's observable recovery semantics. It does not claim that a failed directory fsync is durable across actual power loss; it verifies that retry re-establishes the requested sync step without duplicating the logical transition.

## Commit

- `4b33112e84695a9fc057fd0b6f43365fd92567af`

## Validation

Not executed in this session. No formatting, compile, unit, race, vet, or platform result is claimed.

## Next

Inspect cross-platform directory durability behavior, particularly the Windows no-op sync implementation, and make the API/documentation explicit about the durability guarantee. Add platform-specific tests or capability reporting so callers can distinguish atomic visibility from power-loss durability.
