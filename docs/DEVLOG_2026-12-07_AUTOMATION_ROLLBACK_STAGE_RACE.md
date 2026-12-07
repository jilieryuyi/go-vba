# 2026-12-07 — Rollback racing an in-flight Stage clone

## Coverage

Added `internal/runtime/automation_owned_reference_rollback_stage_race_test.go`.

The test blocks the candidate's native-reference clone inside Stage, runs Rollback while the candidate is still being constructed, then releases the clone barrier. It verifies Stage observes the terminal transaction and rejects the candidate, the rejected candidate is released exactly once, and the transaction has no staged values, snapshots, or pending owners left.

This locks down the intended two-phase Stage behavior: acquire/clone outside the transaction lock, then re-check terminal state under the lock before publishing the candidate.

## Verification

Regression test committed. It has not yet been executed in a runner-backed Go test job.
