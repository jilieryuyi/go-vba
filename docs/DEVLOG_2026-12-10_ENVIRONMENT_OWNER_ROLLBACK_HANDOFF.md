# Environment owner rollback handoff — 2026-12-10

## Change

Added `TestEnvironmentCloseRetriesOwnerRegisteredRollbackAndPrunesRegistry` to `internal/interpreter/environment_owner_token_test.go`.

The regression exercises the cross-layer path rather than manually registering a cleanup handle:
1. An owner-aware Host Retain returns both a lease and an injected acquisition error.
2. The rollback Release fails once, producing a pending cleanup handle registered with the Environment's `ObjectReferenceOwnerToken`.
3. The exact pending handle is handed to Environment's ordered clone-cleanup queue.
4. `Environment.Close` retries and completes the cleanup.
5. The test verifies the Environment queue and token's parallel diagnostic registry are both empty, `Done` is closed, and Host Retain/Release counts are exact.

This pins the contract that Environment owns ordered retry while OwnerToken's registry remains a diagnostic index and is pruned after Environment cleanup.

## Commit

- `782676c1` — add cross-layer Environment/OwnerToken rollback handoff regression test.

## Validation

No local Go test execution is available in this workflow. GitHub Actions must provide executable validation; previous workflow runs have failed before test steps were created.
