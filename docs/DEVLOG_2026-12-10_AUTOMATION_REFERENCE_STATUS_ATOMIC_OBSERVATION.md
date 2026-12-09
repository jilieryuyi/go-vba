# Automation reference cleanup status atomic observation — 2026-12-10

## Finding

The active-owner lifecycle check in `AutomationOwnedReferenceCell.RetryCleanupStatus` previously captured `cell.owner`, released `cell.mu`, and only then inspected the owner's mutex-protected state. A concurrent `Write` or `Close` could replace the cell's owner between those operations. The status result would then describe an obsolete owner generation rather than one coherent cell state.

## Change

The completion check now keeps `cell.mu` held while inspecting the current owner's lifecycle fields under `owner.mu`. This follows the existing cell-to-owner lock order used by snapshot admission, and makes the queue and active-owner checks one stable observation. No external Automation Release callback is invoked in this critical section.

Commit:
- `79c2e9363e2e47831af72b1522b52cad7f1fc7e1` — `fix(runtime): observe reference cleanup status atomically`

## Validation

No local Go test execution is claimed. GitHub Actions runs in this development session have continued to terminate before runner initialization (`runner_id: 0`, `steps: []`), so they provide no code-level test result.

Recommended validation:

```sh
gofmt -w internal/runtime/automation_owned_reference.go
go test ./internal/runtime -run 'TestAutomationOwnedReferenceCellRetryCleanupStatus' -count=50
go test -race ./internal/runtime -run 'TestAutomationOwnedReferenceCellRetryCleanupStatus' -count=30
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Review lock ordering across cell, owner, transaction, and resource-scope locks. Preserve the rule that callbacks execute outside lifecycle mutexes while status snapshots remain internally consistent.
