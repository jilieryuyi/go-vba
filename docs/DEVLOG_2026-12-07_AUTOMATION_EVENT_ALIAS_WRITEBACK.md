# Automation event aliased-wrapper write-back

Date: 2026-12-07

## Scope

Added regression coverage for Automation event ByRef arguments whose distinct Go wrapper objects expose the same stable physical-location identity.

## Contract captured by tests

- Snapshot a shared physical location only once before write-back.
- Merge staged alias results into one host write; the final parameter value is the value committed for that location.
- If that single write reports an error after partially mutating host storage, attempt exactly one restoration using the single original snapshot.
- Do not issue duplicate rollback writes for aliases of the same physical location.

## Regression tests

- `TestAutomationEventWriteBackCommitsAliasedWrappersOnce`
- `TestAutomationEventWriteBackRollsBackAliasedWrappersOnce`

The rollback test deliberately mutates the shared backing storage before returning an error. It verifies that the original value is restored and that the write sequence contains only the failed commit and one rollback.

## Verification

No local Go command was executed. The previous Actions log download endpoint returned 404 for the earlier run, so its failure reason could not be diagnosed from logs. Run:

```sh
gofmt -w internal/interpreter/automation_event_identity_test.go
go test ./internal/interpreter -run 'TestAutomationEventWriteBack(CommitsAliasedWrappersOnce|RollsBackAliasedWrappersOnce)$' -count=1
go test -race ./internal/interpreter
go test ./...
go test -race ./...
go vet ./...
```
