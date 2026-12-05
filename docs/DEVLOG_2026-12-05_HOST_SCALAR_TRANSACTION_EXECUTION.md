# 2026-12-05 — Host scalar ByRef transaction execution

## Delivered

The Host transaction descriptor is now consumed by the interpreter's actual public-procedure invocation path for scalar ByRef arguments.

- Snapshot transaction descriptors during invocation preflight and validate coordinator identity, transaction domain, location identity, opaque handles, and canonical ByRef alias identity.
- Require every participating non-Missing ByRef location in a transactional invocation to participate in the same coordinator/domain. Mixed transactional and legacy ByRef write-back is rejected rather than presented as atomic.
- Reject array parameters with transaction descriptors until the array value + metadata contract can be committed atomically.
- Acquire the existing Host invocation leases before opening the transaction.
- Begin one transaction over the deduplicated, deterministically sorted location set.
- Read scalar values from the transaction snapshot, preserving read-your-writes behavior within the transaction adapter contract.
- Stage each canonical ByRef location once and commit once after VBA execution succeeds.
- Roll back when VBA execution, staging, or commit fails; always close a successfully opened transaction.
- Convert panics from Begin, Read, Stage, Commit, Rollback, and Close into ordinary invocation errors so cleanup can run.

## Regression coverage added

- Multiple scalar ByRef arguments share one Begin/Commit/Close lifecycle and are written atomically.
- A VBA execution error rolls back the transaction and does not publish staged values.
- An atomic Commit error triggers Rollback and leaves the test Host storage unchanged.
- Tests assert that the legacy reference Read/Write methods are not used by the transaction execution path.

## Boundaries

- The first implementation intentionally supports scalar ByRef only. Host array transaction descriptors are rejected; they must be integrated with array value and metadata as one staged record, including ReDim/Erase/Preserve.
- One invocation may use one coordinator identity and transaction domain. Cross-domain atomic commit is not claimed.
- The transaction coordinator contract remains responsible for snapshot consistency, read-your-writes, location-set enforcement, and all-or-nothing Commit semantics.
- Invocation currently supplies context.Background because the existing Session invocation API does not accept a caller context. A context-aware public API can be considered separately.
- Go formatting, targeted tests, go test ./..., and go vet ./... have not yet been executed in this environment. The latest GitHub Actions job failed before runner allocation (runner_id=0, steps=[]), so it provides no source-level result.

## Next

1. Verify this implementation with a functioning Go 1.23 runner.
2. Add alias-wrapper and preflight rejection tests for mismatched domains, missing descriptors, and invalid location identity.
3. Add context-aware invocation support.
4. Design the atomic array transaction payload: array value, bounds, element declaration metadata, and storage metadata must share one commit boundary.
5. Add transaction-aware ReDim, Erase, and Preserve integration without falling back to scalar writes.
