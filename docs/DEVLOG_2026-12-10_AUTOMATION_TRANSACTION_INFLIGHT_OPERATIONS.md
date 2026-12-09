# Automation reference transaction in-flight operations — 2026-12-10

## Finding

Transaction `Stage` and `Read` perform potentially re-entrant Automation cloning after releasing `tx.mu`. A concurrent or re-entrant `Rollback` can mark the transaction terminal and drain its currently known owners while one of those operations is still cloning. The operation may subsequently discover the terminal transaction and perform late candidate/snapshot cleanup. Before this change, `LifecycleStatus` and `RetryCleanupStatus` could report cleanup complete without accounting for that in-flight work.

## Change

Added `activeOperations` to `AutomationOwnedReferenceTransaction`.

- `Stage` registers an in-flight operation before cloning its candidate and unregisters only after all acceptance/rejection and cleanup handling has finished.
- `Read` registers after successfully pinning its source snapshot and unregisters after snapshot cloning and any late cleanup retention.
- Transaction lifecycle and cleanup completion now require `activeOperations == 0`.

The counter is protected by `tx.mu`. No external Clone or Release callback runs while that mutex is held.

## Regression coverage

Extended:
- `TestAutomationOwnedReferenceRollbackRejectsInFlightStageAndReleasesCandidate`: lifecycle remains incomplete after Rollback while Stage's clone is blocked, then completes after Stage rejects and releases its candidate.
- `TestAutomationOwnedReferenceReadRetainsOwnerWhenRollbackFinalReleaseFails`: lifecycle remains incomplete while Read is pinned, and becomes complete only after the failed final Release is retried.

Commits:
- `f57b9d52ca3189740cde08087ad4426a1dbd878a` — track in-flight Stage operations.
- `8aacc6a00fcc350e5766a2cb252f853f6102e4f4` — include in-flight snapshot reads.
- `2d12889c0f6fe5ed8edd4de8454d8977471a9193` — Stage/Rollback regression test.
- `d77e29458f77efb375f794bfb4c7dd0bdf3e82ec` — Read/Rollback regression assertions.

## Validation

No local Go execution is claimed. Run:

```sh
gofmt -w internal/runtime/automation_owned_reference.go internal/runtime/automation_owned_reference_rollback_stage_race_test.go internal/runtime/automation_owned_reference_read_rollback_cleanup_test.go
go test ./internal/runtime -run 'TestAutomationOwnedReference(RollbackRejectsInFlightStageAndReleasesCandidate|ReadRetainsOwnerWhenRollbackFinalReleaseFails)' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedReference(RollbackRejectsInFlightStageAndReleasesCandidate|ReadRetainsOwnerWhenRollbackFinalReleaseFails)' -count=30
go test ./...
go test -race ./...
go vet ./...
```
