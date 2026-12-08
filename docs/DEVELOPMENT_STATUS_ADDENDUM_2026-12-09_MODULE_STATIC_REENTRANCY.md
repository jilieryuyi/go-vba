# Development status addendum — Module/Static and clone rollback reentrancy

Date: 2026-12-09

## Completed

- Added `TestEvaluationContextRetainsRootForCallbackEnqueuedCloneRollback`: a clone rollback Release callback registers a second failed rollback handle while Environment.Close is draining its detached batch. The test verifies the root Environment remains attached and teardown retries both handles on the next Close.
- Added `TestEvaluationContextCloseRetainsModuleAndRootAfterModuleVariableCleanupEnqueue`: a Module-owned variable's object cleanup callback registers another cleanup entry; the Module scope remains retryable and the project root is not released prematurely.
- Added `TestEvaluationContextCloseRetainsModuleAndRootAfterStaticVariableCleanupEnqueue`: the same scenario is exercised for a Procedure Static scope; Static, Module, and root dependencies remain registered until retry succeeds.
- The existing `TestEnvironmentClosePreservesReentrantPendingCloneCleanup` already verifies FIFO ordering for Environment-level clone rollback callbacks; the new context test extends coverage to parent-scope retention.
- Commits:
  - Module/Static regression coverage: `8838a662117c2ef4632d1650c250c3d4c6cb398c`
  - Context-level clone rollback regression: `6a9475ec41f76a9ade4f8006775d371d65d6b8d2`
  - Correct scope-state assertions: `f8513fb6070e7612ce42c1e283e0bef088f0e11f`
  - Correct dependency-boundary assertions: `332db9be1b81f3e90ee0f6036844ef8d0961a116`

## Verification

- Latest commit combined status currently has no statuses, and no push workflow run was returned for the regression commits.
- No local Go execution environment was available in this task context. Compilation, focused tests, full test suite, vet, and race validation remain unverified.

## Next

- Audit cleanup ownership and retry ordering for module/static environment aliases and shared Environment pointers.
- Inspect class termination and module reset interactions with newly registered cleanup obligations.
- Obtain usable CI logs; do not treat absent statuses as a pass.
