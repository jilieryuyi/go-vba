# Development status addendum — proxy write failure invalidates Automation ByRef snapshots

Date: 2026-12-09

## Change

- Added `TestEnvironmentProxyWriteFailureInvalidatesPendingAutomationByRefSnapshot` in `internal/interpreter/environment_automation_byref_integration_test.go`.
- The test binds an Automation ByRef cell and then injects a proxy/Host setter that returns an error after the assignment preflight has succeeded.
- It verifies that the failed proxy write advances the caller variable's dispatch revision conservatively, causing the older Automation write-back snapshot to be rejected.
- It also verifies that this stale-snapshot preflight rejection does not create a compensation obligation: no Automation destination write has begun.

## Contract clarified

A proxy setter error is not proof that the target remained unchanged. The interpreter therefore invalidates older snapshots before invoking the callback. This is deliberately conservative and prevents stale ByRef data from overwriting a potentially partially-mutated external target.

The regression does not claim that the interpreter can roll back arbitrary external side effects performed by a Host callback. That requires an explicit Host transaction/compensation contract.

## Commits

- `99978065f52eb81f6c2ac4952f81c8722455c6ce` — add proxy failure regression
- `9e24d8a73ebe97cff463131267d92ed93047800d` — add required assignment-kind import

## Verification

No Go test, race detector, vet, or Windows native Automation result is claimed in this batch. The change is committed to the default branch; workflow execution must be checked separately.
