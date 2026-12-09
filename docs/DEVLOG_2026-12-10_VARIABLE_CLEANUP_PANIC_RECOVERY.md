# Panic recovery in variable object cleanup — 2026-12-10

## Regression coverage

Added `TestVariableObjectCleanupPanicRemainsRetryableAndVisible` to `internal/interpreter/variable_reentrant_object_cleanup_test.go`.

A test lease panics on its first `Close` call and succeeds on the second. The test verifies that the cleanup boundary converts the panic into an error, retains the failed Variant for retry, keeps the variable cleanup obligation visible, reports one pending object cleanup through Environment diagnostics, and clears the obligation after a successful retry.

This complements the nested in-flight batch test: nested callbacks exercise reentrant queue accounting, while this case exercises the failure path when a Host Release callback panics.

## Verification

The test was committed, but this environment has not run the Go test suite locally. Earlier GitHub Actions runs for this repository completed with failed jobs whose `steps` arrays were empty; job log retrieval returned BlobNotFound. Do not interpret those runs as evidence that this test or the package passed or failed. Inspect the new run's job execution and logs before drawing a conclusion.

## Follow-up

Continue with Environment close reentrancy and concurrent cleanup entry points only after confirming their synchronization contract. In particular, do not replace the in-flight counter with an atomic merely on speculation: first establish whether retry entry is intended to be concurrently callable or serialized by Environment lifecycle locks.
