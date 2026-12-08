# Development status — Environment Close lease fencing

Date: 2026-12-09

## Regression coverage

Added TestEnvironmentCloseRejectsActiveSingleAndBatchDispatchLeases in internal/interpreter/environment_automation_byref_integration_test.go.

The test covers both lease capabilities independently:

- An active single-reference lease makes Environment.Close return ErrEnvironmentClosing.
- An active batch lease produces the same result.
- Releasing either lease permits a subsequent Close to complete.
- Once closed, the Environment rejects new single and batch lease acquisition with ErrEnvironmentClosed.

This verifies the lifecycle consequence of the shared dispatchMu, in addition to the existing single-vs-batch mutual-exclusion regression.

## Scope

The guarantee remains limited to Environment-backed DispatchReferences. It does not establish synchronization for arbitrary proxy l-values or native Automation caller-storage adapters, and it does not make general Environment operations concurrency-safe.

## Validation boundary

The latest Actions run associated with the preceding Environment lease-unification change failed both Go 1.23 jobs before exposing steps or logs. The new regression is committed but has not been executed; no compile, test, or race-detector pass is claimed.

## Next work

Continue the adapter inventory: identify proxy-backed references and native Automation caller-storage implementations, then verify that any single-reference and batch lease capabilities for the same storage domain use one shared lock and stable identity across wrappers and independent dispatch sets.
