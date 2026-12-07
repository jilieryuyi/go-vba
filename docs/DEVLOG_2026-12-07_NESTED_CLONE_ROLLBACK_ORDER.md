# Devlog — nested Automation clone rollback ordering (2026-12-07)

## Scope

Expanded the ownership regression suite from shallow arrays to a three-level nested SAFEARRAY/VARIANT tree.

## Regression covered

The test acquires two cloned object references in traversal order, then injects a failure at the deepest leaf. Both acquired clones fail their first rollback Release. It verifies:

- rollback attempts happen in reverse acquisition order;
- the returned `AutomationCloneError` retains a retryable cleanup scope;
- retry preserves the same reverse order;
- successful retry is idempotent;
- source wrappers, including the failing source leaf, are never released by clone rollback.

## Verification status

Committed the regression test to `main`. GitHub Actions results must be checked separately; this environment has previously reported completed jobs without runner steps, so no test pass is claimed until actual Go test steps are visible.
