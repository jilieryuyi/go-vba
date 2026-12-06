# Clone Transaction Cleanup Ownership Handoff

Date: 2026-12-07

## Finding

The runtime already exposed `PendingObjectReferenceCleanup` when a failed clone transaction could not release every partially acquired reference. Several interpreter call sites returned the joined error without taking ownership of that retry handle. The runtime rollback was correct, but the cleanup handle could become unreachable after the operation returned.

Affected boundaries:
- `Environment.Declare`: a failed initial clone has no variable cell yet, so its owning Environment must retain the retry handle.
- `variable.assignValue`: a failed replacement clone belongs to the variable's owning cell and must be retried with that cell.
- `Environment.GetOwned`: the Environment owns the snapshot operation and retains its failed rollback handle.
- Host member argument cloning and procedure return-value cloning: the EvaluationContext owns these operations and must retain their handles until teardown.

## Changes

- Added Environment-level pending clone cleanup storage for failed declaration and GetOwned clone transactions.
- Added variable-cell pending clone cleanup storage; `retryObjectCleanup` retries these handles alongside failed prior-value releases.
- Environment.Close retries scope-owned clone cleanup handles and preserves failures for later Close calls.
- Added `EvaluationContext.retainPendingCloneCleanup`; Host argument and procedure return clone failures now transfer the handle to context teardown.
- EvaluationContext.Close already retries its pending clone cleanup queue; the new handoff makes that queue reachable from these call sites.

## Regression coverage

Added `internal/interpreter/environment_pending_clone_cleanup_test.go`:
- Failed initial declaration retains a partial Clone wrapper after its first Release fails; Environment.Close retries successfully.
- Failed variable assignment retains the transaction cleanup on the variable cell; Environment.Close retries successfully.
- EvaluationContext accepts a runtime pending cleanup handle and retries it during Close.

## Commits

- Environment ownership queue: `24df957abda0b722c465a3fc67ab2b2e2e0f8cd9`
- Variable-cell ownership queue: `4eee39afb8a56a4d5bff91bb71e114dd0e32149f`
- EvaluationContext handoff helper: `885e52736148a19e93e3e671d5553d6f361c6fc0`
- Host argument and procedure return handoff: `694d89c7f9ed403d6bbcaea0d55425628b7872a2`
- Regression tests: `4e60a53f7973e1539c888d59f66af3622a1de41a`, `7612155c361d7e76604b0304b0512baefed4baa4`, `3faf71fac15779816e7f0532ea64b5bcb7a3230a`

## Verification

Actions run `47679909296` reports Linux Go 1.23 and Windows native Automation jobs as failed, but both Jobs API entries have `steps: null` and no log URLs. No artifacts are available. This does not establish whether formatting or Go test commands ran. No local gofmt, go test, race, or vet pass is claimed.

## Follow-up

- Audit remaining `CloneOwnedObjectReferences` call sites outside context.go and environment.go for the same ownership transfer requirement.
- Review the order between pending clone cleanup, variable cleanup, and parent scope teardown.
- Continue the panic/reentrancy contract audit for Host adapter retain/release callbacks.
