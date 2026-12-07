# Multi-object UDT partial-clone rollback — 2026-12-07

Added `internal/interpreter/host_udt_partial_clone_rollback_test.go`.

`TestHostUDTPartialCloneRollbackContinuesAndRetriesOnlyFailedLeaf` exercises a three-field UDT whose object references are acquired in deterministic field-name order. The third acquisition returns a non-nil partially acquired clone together with an error. Rollback must visit acquired references in reverse order, continue after the middle reference's transient Release error, and preserve only that failed leaf for a later context-close retry.

The test checks:
- acquisition order `A, B, C`;
- initial rollback order `C, B, A`;
- both the acquisition failure and rollback Release failure remain discoverable through the returned error chain;
- only the failed `B` reference is retried;
- repeated `EvaluationContext.Close` does not release any leaf twice.

Commit: `31b68afda641026b8ec904d501f37ebbb64ac361`.

Runner-backed validation is pending. The immediately preceding Actions run returned failed jobs with no step metadata or retrievable logs, so that result does not establish whether tests ran or failed.
