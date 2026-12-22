# 2026-12-22 — Owned-reference transaction timeout continuation

## Repository state

- Repository: `jilieryuyi/go-vba`
- Target branch: `main`
- HEAD inspected before this note: `23a3ac774b7933d3db2a92b683e7c74ce7193ad1`
- Latest commit: `docs: record StageBatch cleanup retry fix`
- CI is intentionally excluded from development decisions per user instruction.

## Plan and progress

| Item | Status | Progress |
|---|---|---:|
| Reconcile current-main source and prior failure report | Complete | 100% |
| Preserve the StageBatch partial-clone cleanup retry fix | Complete (source-reviewed; execution not verified here) | 100% |
| Identify the remaining Commit/Read/Close timeout wait site | Blocked on complete goroutine dump and exact failing checkout SHA | 40% |
| Apply the smallest synchronization correction, if a lock cycle is proven | Not started | 0% |
| Extend the existing owned-reference regression tests | Not started; keep in `internal/runtime/automation_owned_reference_test.go` | 0% |
| Run focused and full local Go tests where an exact checkout is available | Not run in this environment | 0% |

## Findings

1. The preceding StageBatch regression was fixed in commit
   `2fef539c0f8458295cb379bdbc2f846b68245a67`. When a batch clone partially
   fails, its cleanup scope and already-cloned owners are enqueued and the
   shared ordered cleanup drain is now attempted. The cleanup queue sorts
   owners and clone scopes by their common acquisition sequence and releases
   newest resources first.
2. Current source keeps the transaction implementation and its tests together
   in `internal/runtime/automation_owned_reference.go` and
   `internal/runtime/automation_owned_reference_test.go`; no new test file is
   needed.
3. Reviewed `Commit`, `closeOwners`, `RetryCleanupStatus`, transaction
   `Begin`, and cell `Read`. Commit releases cell locks and the global
   commit mutex before invoking Release callbacks. Cleanup uses a non-blocking
   `TryLock` to avoid waiting on a callback that re-enters cleanup.
4. The remaining named regression,
   `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases`,
   follows Begin → Stage → Commit → Read → Close synchronously in its test
   body. The previously supplied timeout excerpt did not include the blocked
   test goroutine's frame. Current source review alone does not prove a lock
   cycle or justify changing synchronization.
5. Prior test summaries have varied substantially (including broad failure
   counts and a single named timeout), and the supplied excerpts do not
   establish that the test process was built from the current remote HEAD.
   Treating a failure count without the exact checkout SHA as a source defect
   would risk changing correct code to match stale output.

## Next actions

1. Obtain the exact checkout SHA used by the failing `go test` invocation.
2. Capture the complete, untruncated timeout goroutine dump, especially the
   test goroutine and all goroutines holding or waiting on transaction, cell,
   owner, and cleanup locks.
3. Reproduce the named test against that exact revision, then against current
   `main`.
4. Only after the blocked frame establishes a concrete lock-order or lifecycle
   defect, make the minimal fix and add the regression case to the existing
   `automation_owned_reference_test.go`.
5. Run focused tests and then `go test ./... -count=1` locally when the
   checkout is available. Do not inspect or use CI results.

## Validation boundary

- Source review completed for the current remote branch.
- No local Go test, build, vet, or gofmt result is claimed because this
  environment cannot obtain a local checkout from github.com.
- No speculative synchronization change was made.
