# Environment Close admission during an in-flight declaration clone

Date: 2026-12-11

## Regression added

Added `TestEnvironmentCloseRejectsWhileDeclarationCloneIsInFlight` in `internal/interpreter/environment_close_inflight_declaration_clone_test.go`.

The test blocks an owned Automation object's clone callback while `Environment.Declare` is retaining the initial value. It then attempts `Environment.Close` before the clone callback returns.

Assertions cover:
- Close rejects admission with `ErrEnvironmentClosing` while declaration owns the dispatch read lease;
- no object Release occurs before the clone has been committed to the Environment;
- declaration succeeds after the external clone callback is released;
- the subsequent Close releases the newly owned clone exactly once;
- teardown reaches `closeComplete`.

This complements the in-flight rollback-retry tests: those cover teardown while cleanup is already pending, while this test covers teardown admission during the original acquisition/clone operation.

## Commit

- `145da8f0d351dba410787b31e0a4d529d52291a6` — in-flight declaration clone regression.

## Validation

The regression is committed but has not been executed locally. GitHub Actions runs for the preceding commits terminated without usable job logs; no passing test result is claimed.
