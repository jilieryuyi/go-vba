# Bounded staging-store lock stripes

Date: 2026-12-10

## Implementation

- Replaced the process-global path-to-mutex map in `host_argument_transaction_staging_store.go` with a fixed array of 256 mutex stripes.
- The path is hashed with FNV-1a to select a stripe. The same operation path always selects the same mutex, preserving in-process Save serialization.
- Hash collisions can serialize unrelated operations but cannot weaken exclusion for identical paths.
- The lock registry now has constant memory usage instead of retaining one mutex for every distinct transaction path observed during the process lifetime.
- Added `TestHostArgumentTransactionStagingLocksAreBoundedAndStable`, which verifies stable same-path selection and the fixed upper bound across thousands of generated paths.
- Existing concurrent identical-Save coverage remains in `host_argument_transaction_staging_store_test.go`.

## Commits

- `9dde6cc9d40325cdcf9e8da71d5a89b6a86854f5` — replace unbounded staging lock map with fixed stripes.
- `2189015462c389af254ee0940b402819729d7cbf` — add bounded/stable lock regression.

## Validation

- Actions run `48571131669` failed for both Go 1.23 and Windows native Automation jobs before runner allocation (`runner_id=0`, empty step arrays).
- No compiler output, test output, race result, vet result, or Windows Automation result was produced. The new code and test are committed but remain unverified by execution; no passing result is claimed.

## Next

- Restore actionable CI execution before treating the current Host transaction hardening as validated.
- Continue the durable staging-store audit: cross-process Save/Load races, crash points around atomic publication, filesystem semantics on Windows, and bounded resource behavior for long-lived hosts.
- Preserve the architecture boundary: GoVBA owns the VBA runtime; the existing Go Office kernel is integrated later through the Host Adapter.
