# 2026-12-05 — Public Host ByRef alias transaction integration

## Change

- Added an external-package integration test in `package govba_test`, so the test compiles against the documented public API and cannot reach internal runtime/interpreter contracts.
- Invokes a real VBA procedure with two ByRef parameters backed by distinct public reference wrappers that advertise the same transaction location identity.
- Verifies the public adapter negotiates one transaction, deduplicates the alias location, preserves the first argument's opaque handle as the canonical handle, and commits the shared value.
- The VBA body mutates the first alias and then the second. The expected final value (31 from initial 1) proves the second alias observes the first alias's staged write rather than an isolated copy.

## Scope

This is an integration-coverage addition; it does not change production execution behavior or claim new VBA compatibility. The broader public Host ByRef adapter already exposes identity, lease, versioned-reference, transaction, and array-transaction capabilities. This test specifically covers their scalar transaction bridge and alias identity at the external package boundary.

## Validation

- Commit: added as a standalone external-package test.
- Local Go 1.23 execution is unavailable in this environment.
- GitHub Actions run for the preceding main head reports both jobs failed before runner allocation (`runner_id=0`, no steps/logs). The new test remains unexecuted until a runner is assigned; no gofmt, test, or vet pass is claimed.
