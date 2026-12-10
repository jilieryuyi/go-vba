# 2026-12-10 — StageArray borrowed-value ownership contract

## Finding

The public transaction adapter now gives `ReadArray` an independently owned native-reference snapshot. The paired `StageArray` path has a different boundary:

- `publicHostArgumentTransactionAdapter.StageArray` validates the Variant/metadata pair.
- It passes `Value{inner: value.Clone()}` and cloned metadata to the Host callback.
- `Variant.Clone` is a semantic copy; it does not create an independent native object-reference lease.
- The callback is synchronous. The interpreter still owns its source Variant while the callback runs, but that does not grant the transaction a lease after the callback returns.

It would be incorrect to replace this with `CloneOwnedObjectReferences` and silently assume ownership transfer: the public `StageArray` signature has no returned lease, release handle, or explicit ownership-transfer result. Such a change could leak references or leave the Host transaction and interpreter both believing they own the same cleanup obligation.

## Contract clarified

`HostArgumentArrayTransaction.StageArray` now documents that its `value` and `metadata` arguments are borrowed for the callback duration. A transaction that retains staged values after returning must retain native references through its own Host-side ownership mechanism. The transaction releases those retained references on Rollback or Close; failed releases must remain retryable under the existing transaction cleanup contract.

This is a contract clarification, not a claim that all third-party transaction implementations already satisfy it.

## Required implementation and regression work

1. Add a native-reference test fixture whose owner records retain/release counts and can fail one release before succeeding.
2. Exercise `StageArray` with object elements, object-valued element defaults where permitted, nested Arrays, and UDT fields.
3. Verify the callback can inspect the borrowed value while the interpreter source remains alive.
4. Verify a transaction that retains a staged snapshot acquires exactly one independent lease per object leaf before returning.
5. Verify Rollback releases the transaction-owned staged snapshot; Commit followed by Close releases it exactly once.
6. Inject StageArray callback error and panic. The interpreter must retain and release its own source snapshot correctly; the transaction must clean any partial retention before reporting failure or keep a retryable cleanup obligation.
7. Inject a transaction-owned Release failure. Close retry must release only outstanding leases and must not double-release successful ones.
8. Verify metadata ElementDefault ownership follows the same rule as the array value; metadata cloning alone is not an ownership operation.
9. Run focused tests, full `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23, then Windows Automation CI.

## Current evidence boundary

- ReadArray native-reference snapshot fix: `f2ca068f`.
- ReadArray ownership regression: `367c6604`.
- StageArray borrowed-value contract clarification: `34edebf5`.
- Actions runs `48451964253` and `48452011798` failed before runner allocation (`runner_id: 0`, no steps). No Go test, race, or vet result is available. Do not report these changes as test-verified.

## Next step

Implement the ownership fixture and an explicit Host transaction test double that retains staged references with its own lease registry. Do not change the production StageArray adapter to transfer owned snapshots until the public API has an explicit, testable ownership-transfer contract.