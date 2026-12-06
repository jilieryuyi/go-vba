# Automation Resource Transfer and Active Scope Uses

Date: 2026-12-07

## Finding

`AutomationResourceScope.BeginUse` leases prevent a scope's `Close` from releasing resources while an operation is using them. `TransferTo` previously checked whether either scope had begun closing, but did not check whether the source scope still had active leases. A transfer could therefore move a resource to a target scope that closes immediately, releasing the resource while a source-scope operation still relies on it.

## Change

- `TransferTo` now rejects moving a resource out of a source scope while `activeUses > 0`.
- The check is performed while holding the source scope lock, under the existing transfer serialization, so lease acquisition/release and transfer observe a consistent state.
- Rejected transfers leave both registries and the resource's owner unchanged.
- Once all source leases are released, the same transfer can succeed normally.

## Regression coverage

Added `TestAutomationResourceTransferRejectsActiveSourceUse`:
- Acquires a source-scope use lease.
- Verifies transfer is rejected and neither scope's ownership registry changes.
- Releases the lease and verifies transfer succeeds.
- Closes the source and target scopes and verifies exactly one cleanup invocation, owned by the target.

## Verification

The change was committed through the GitHub contents API. A local Go toolchain and Actions execution result were not available in this session; no `go test` or race-detector pass is claimed.

## Follow-up

- Consider whether resource dependency groups should support an atomic group-transfer API rather than rejecting independent transfer of linked resources.
- Add a deterministic test for transfer racing the final source lease release.
