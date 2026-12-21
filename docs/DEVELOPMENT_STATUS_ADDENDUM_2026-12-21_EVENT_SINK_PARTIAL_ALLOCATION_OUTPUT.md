# 2026-12-21 — Event Sink partial first-allocation output rollback

## Plan and progress

- [x] Continue the Event Sink native-allocation failure-atomicity audit in the existing Windows Automation test module.
- [x] Add a regression where the first allocator returns a non-nil native allocation together with an error.
- [x] Verify construction immediately attempts to free that partial output, preserves both the allocation error and a transient cleanup error, and exposes retryable cleanup.
- [x] Verify retry frees the allocation exactly once after the transient failure and subsequent cleanup is idempotent.
- [ ] Execute the focused Windows amd64 Event Sink tests and the complete CI matrix on actual runners; inspect and repair any confirmed failures.
- [x] Re-audit existing Event Sink constructor tests: both first-allocation and second-allocation non-nil-output-plus-error cases already have coverage, including cleanup retry and idempotence. Avoid duplicate test cases.\n- [x] Audit caller-supplied GetIDsOfNames metadata normalization and reject blank/ambiguous names before native allocation.\n- [ ] Continue the Event Sink constructor audit for panic boundaries and metadata/registration rollback boundaries.

## Implementation

- Existing coverage is in `TestNativeAutomationEventSinkConstructionRetainsFirstPartialAllocation` and `TestNativeAutomationEventSinkConstructionRetainsPartialAllocationCleanup`; no additional test is needed for the same first/second partial-output cases.\n- A redundant duplicate first-allocation regression was removed in commit `7b413e1484ca424471bd213c813e61b4e432aa9f` to keep the module concise.
- Test remains in `internal/runtime/automation_event_sink_windows_test.go`; no new test file was created.
- This covers the distinct contract where an allocator returns both a usable output pointer and an error. It complements the existing panic-before-return regression, where the caller cannot observe an output that never crossed the callback boundary.

## CI checkpoint

- Latest known pre-change Actions run #27600 (ID `50802967064`) for documentation HEAD `8951d173cfdff9f57fc051c24799a3f734ec6333` was Pending with zero jobs when inspected.
- The new test commit requires its own runner-backed validation. Pending/cancelled runs and runs with no jobs are not counted as test passes.
- Actions run #27601 (ID `50803526468`) for test commit `36252044` and run #27605 (ID `50803709415`) for duplicate-test cleanup commit `7b413e14` both completed as Cancelled; both Jobs API responses were empty. No source diagnostics were produced, so neither is a test failure with source diagnostics nor a pass.\n- Workflow definition `.github/workflows/ci.yml` has `cancel-in-progress: false`; it intentionally replaces stale queued runs on the same ref, so rapid consecutive commits can leave intermediate runs without jobs. Batch related updates and validate the final head instead.\n- Progress: existing allocation audit and name metadata validation complete; runner-backed execution and the next constructor boundary remain open.\n- Implementation commits: `84572ef9832130b1d02a078603ceb713db74751a`, `645f24beab4714c16e1f674e5076a3453fda7528`; plan commit: `3b52338f66edad877c5e7d4e06a6275c6c91de12`.\n- Status: allocation partial-output behavior is already covered; no redundant test retained. Name lookup metadata now rejects whitespace-only and case/whitespace-normalized duplicate names before allocation. Executable validation pending.
