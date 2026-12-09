# AutomationOwnedValue snapshot/Close admission guard — 2026-12-10

## Finding

The deferred-close handoff fix guarded `Take` and `Replace`, but `beginSnapshot` still admitted new snapshots while `closeRequested` was true. During the interval after a cleanup retry clears `closing` and before `Close` takes over teardown, this could extend the owner's lifetime and race with the accepted Close request.

## Change

- Make `beginSnapshot` reject `closeRequested` as well as `closed` and `closing`.
- Add `TestAutomationOwnedValueRejectsSnapshotAfterCloseRequested`.
- Verify rejected Snapshot does not increment `activeSnapshots` or release the current value prematurely.

Commits:
- `02e7d652649152cc9f0688617a24c9bedb45cc7a` — enforce snapshot admission guard.
- `a2aa277607cfce857372af385fcafee1401c307e` — add regression test.

## Validation

No successful local Go test or race run is claimed. Recent GitHub Actions jobs have been failing before any runner steps execute (`steps: []`, `runner_id: 0`), so their result does not establish a code-level test failure or pass.

Recommended validation:

```sh
gofmt -w internal/runtime/automation_owned_value.go internal/runtime/automation_owned_value_cleanup_test.go
go test ./internal/runtime -run 'TestAutomationOwnedValue(RejectsSnapshotAfterCloseRequested|RejectsTransfersAfterCloseRequested|TakeRejectsDuringPendingCleanupRetry)' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedValue(RejectsSnapshotAfterCloseRequested|RejectsTransfersAfterCloseRequested|TakeRejectsDuringPendingCleanupRetry)' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Audit all public owner operations and cell transaction entry points against the same admission invariant: once Close has been accepted, no new read snapshot or ownership transfer may begin.
