# 2026-12-08 — three-level error recovery and Host transaction ownership

## Scope

Add a three-level Root → Middle → Leaf regression for VBA error-handler ownership while a Host-backed ByRef argument is active.

## Scenarios

Added `TestHostTransactionThreeLevelErrorRecoveryRespectsHandlerOwnership` with two subtests:

- `MiddleHandlesLeaf`: Leaf raises error 725; Middle captures it and executes `Resume Next`; Root continues and then independently handles error 726. This verifies the Root handler remains enabled while the Middle handler owns the Leaf failure.
- `RootHandlesPropagatedLeafError`: Middle has no handler, so Leaf's error 725 propagates through Middle to Root. Root captures it and uses `Resume Next`, skipping only the failed Middle call.

Both cases assert the Middle's earlier Host ByRef increment is published once (11), transaction Commit occurs once without Rollback, and no handler-active state leaks. The scenario-specific assertions distinguish which stack frame handled the error and which statements were skipped.

## Commit and verification

- Test commit: `8ce6a2f9407f0a3d43bd59197c1f9cf75d6e241d`.
- Tests have not been executed; formatting and runtime behavior remain unverified.
