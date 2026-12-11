# Cleanup dependency ownership handoff races

Date: 2026-12-11

## Implementation

Added `internal/interpreter/cleanup_dependency_ownership_race_test.go`.

- `TestCleanupDependencyOwnershipTransferRejectsStaleOwners` verifies that a stale callback using `TransferFrom` cannot reclaim a token after the obligation has moved to a newer owner. It checks current-owner accounting, stale-owner accounting, registry validation, and final completion.
- `TestCleanupDependencyRegistrationRacesPrerequisiteCompletion` releases edge registration and prerequisite completion concurrently. It accepts only the two lock-linearized outcomes: edge publication wins and blocks prerequisite completion, or prerequisite completion wins and the later edge is rejected as unknown. Every outcome must drain all obligations and preserve registry invariants.

## Validation

Commit: `a22108757137dee6684c32f4c61fe8f64b2c61e6`.

The test has been committed but has **not** been executed locally in this workflow. A passing result is not claimed. GitHub Actions must be checked for a usable runner; the recent runner-provisioning failures have produced no test-step logs.

## Next

1. Extend the reference model to include owner transfers and stale-owner attempts.
2. Run this focused test under `go test -race` and the full suite when a Go 1.23 runner is available.
3. Continue tracing cleanup callback ownership through reentrant enqueue, panic recovery, and Context.Close retry.
