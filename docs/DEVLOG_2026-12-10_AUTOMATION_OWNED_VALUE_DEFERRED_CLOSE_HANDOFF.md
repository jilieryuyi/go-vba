# AutomationOwnedValue deferred Close handoff — 2026-12-10

## Finding

A second lifecycle audit found a handoff window in both `RetryPendingCleanup` and `finishSnapshot`: each path cleared `closeRequested` and released the owner mutex before calling `Close`. During that interval, the owner could appear active to ownership-transfer operations even though a Close request had already been accepted.

`Replace` also did not reject `closeRequested`, unlike the corresponding guard now present in `Take`.

## Change

- Keep `closeRequested` set while retry/snapshot cleanup exits its critical section.
- Consume the deferred request atomically when `Close` takes ownership of teardown.
- Make `Replace` reject `closeRequested` in addition to `closed` and `closing`.
- Add `TestAutomationOwnedValueRejectsTransfersAfterCloseRequested`, covering both `Replace` and `Take` and verifying that the current value remains owned until teardown.

Commits:
- `bd3396806b04e1f4af152193fa7ce767a49c2c21` — preserve the deferred-close state across the handoff.
- `18a7a716b88e04958470d713c946d73e97d1d503` — add regression coverage.

## Validation

The repository's recent Actions runs have been reported as failed before any job steps were recorded. No passing CI result or local Go execution is claimed for this change.

Recommended validation:

```sh
gofmt -w internal/runtime/automation_owned_value.go internal/runtime/automation_owned_value_cleanup_test.go
go test ./internal/runtime -run 'TestAutomationOwnedValue(RejectsTransfersAfterCloseRequested|TakeRejectsDuringPendingCleanupRetry|ConcurrentCloseIsNotLostDuringPendingRetry)' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedValue(RejectsTransfersAfterCloseRequested|TakeRejectsDuringPendingCleanupRetry|ConcurrentCloseIsNotLostDuringPendingRetry)' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Continue auditing all owner state transitions for a consistent rule: once Close is accepted, no new ownership transfer may begin, even if the actual release pass has not started yet.
