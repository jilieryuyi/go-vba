# Dependency-group transfer versus source Close

Date: 2026-12-07

## Change

Added `TestAutomationResourceCompleteGroupTransferRacingSourceClose` with 256 synchronized races between transferring a complete prerequisite/dependent group and closing its source scope.

The test validates the ownership handoff at the scope lifecycle boundary:

- If transfer wins, the source close pass sees no moved resources and the target scope performs both cleanups in dependency order.
- If Close wins, the source scope enters closing before transfer can commit; transfer is rejected and the source close pass remains responsible for both resources.
- In either outcome, both callbacks execute exactly once and both scope registries are empty after closure.

This covers the critical serialization boundary between the global ownership-transfer mutex and the scope's closing state.

## Verification

Committed but not executed here. No test pass is claimed. GitHub Actions must allocate a runner and expose executed steps before the result can be assessed.
