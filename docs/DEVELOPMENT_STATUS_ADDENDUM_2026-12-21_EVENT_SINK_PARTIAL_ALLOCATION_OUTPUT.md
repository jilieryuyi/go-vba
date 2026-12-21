# 2026-12-21 — Event Sink partial first-allocation output rollback

## Plan and progress

- [x] Continue the Event Sink native-allocation failure-atomicity audit in the existing Windows Automation test module.
- [x] Add a regression where the first allocator returns a non-nil native allocation together with an error.
- [x] Verify construction immediately attempts to free that partial output, preserves both the allocation error and a transient cleanup error, and exposes retryable cleanup.
- [x] Verify retry frees the allocation exactly once after the transient failure and subsequent cleanup is idempotent.
- [ ] Execute the focused Windows amd64 Event Sink tests and the complete CI matrix on actual runners; inspect and repair any confirmed failures.
- [ ] Continue the Event Sink constructor audit for second-allocation partial outputs and metadata validation/registration rollback boundaries.

## Implementation

- Test commit: `3625204425221ffc4d74a0c2bb5ebecdcac8afd4`.
- Test remains in `internal/runtime/automation_event_sink_windows_test.go`; no new test file was created.
- This covers the distinct contract where an allocator returns both a usable output pointer and an error. It complements the existing panic-before-return regression, where the caller cannot observe an output that never crossed the callback boundary.

## CI checkpoint

- Latest known pre-change Actions run #27600 (ID `50802967064`) for documentation HEAD `8951d173cfdff9f57fc051c24799a3f734ec6333` was Pending with zero jobs when inspected.
- The new test commit requires its own runner-backed validation. Pending/cancelled runs and runs with no jobs are not counted as test passes.
- Status: regression authored and committed; executable validation pending.
