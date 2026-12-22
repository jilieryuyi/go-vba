- Updated transaction lifecycle and cleanup completion reporting to include the pending immediate queue used by rejected Stage calls re-entered from Release callbacks.
- Added one regression to the existing consolidated internal/runtime/automation_owned_reference_test.go; no new test file.
- Commits: 452d5e9, 483ff59.
- Validation: source-level review only; Go tests were not run. CI ignored by request.


## 2026-12-22 — Duplicate project-target aliases and runtime timeout

- Semantic failure cause: two graph/resolver tests attempted to create multiple aliases for one target through AddProjectReference, contradicting the public duplicate-target rejection contract already covered by project model tests. Updated those fixtures to represent legacy raw metadata directly; graph/resolver still exercise duplicate-edge and identity-cycle behavior.
- Clarified graph documentation to distinguish raw loaded metadata from public mutation API constraints.

## 2026-12-22 — Continuation plan: owned-reference Commit timeout isolation

- **Baseline:** inspected `main` at `9ef408c5bc9272a287b678964655e4470de349c7`. The preceding commit records the project-target alias fixture correction; CI is intentionally ignored.
- **Plan A — Preserve the current runtime ownership invariants (100%, complete):** reviewed `AutomationOwnedReferenceTransaction.Commit`, `closeOwners`, and `RetryCleanupStatus`. Commit publishes staged owners under the global commit lock, releases transaction/cell locks before external Release callbacks, and routes cleanup through the serialized retry queue. No concrete deadlock or ownership violation was established by source inspection alone.
- **Plan B — Isolate the remaining Commit timeout (25%, blocked on evidence):** keep `TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases` in the existing `internal/runtime/automation_owned_reference_test.go`; do not add a separate test file. Obtain a complete local goroutine dump for the blocked test (including the test goroutine and all lock owners), or a focused reproducible trace at the exact current HEAD. Then identify the precise lock cycle before changing synchronization.
- **Plan C — Revalidate transaction lifecycle regressions (0%, pending):** run the focused owned-reference transaction tests and then the package/full Go test suite on the same checkout; preserve all existing assertions and cleanup retry guarantees.
- **Plan D — Update status from verified evidence (in progress):** append findings to this file and keep module tests consolidated. No test execution or CI result is claimed in this GitHub editing session; CI remains ignored.
- **Next action:** request/obtain the full goroutine dump or exact local reproduction. The current source snapshot does not justify a speculative lock-order or mutex change.
