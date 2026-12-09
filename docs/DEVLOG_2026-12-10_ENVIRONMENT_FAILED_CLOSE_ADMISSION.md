# Reject child admission after failed Environment Close — 2026-12-10

## Finding

The parent/child lifecycle tests covered child creation after a successfully
completed parent Close, and they covered parent teardown blocked by a live
child. They did not pin down the intermediate state where the parent has
started teardown, a Host Release fails, and the parent remains retryable.

That state must remain closed to new children. A failed cleanup attempt
preserves ownership for retry; it must not reopen the lexical scope or allow
new descendants to be attached to an Environment whose variables have already
been marked unavailable.

## Regression

Added
`internal/interpreter/environment_parent_failed_close_admission_test.go`,
`TestEnvironmentRejectsChildCreationAfterFailedParentClose`.

The test declares a parent-owned Host object whose first Release fails. After
the first Close returns with the parent incomplete, child construction must
return `ErrEnvironmentParentClosed` and leave the parent child registry
unchanged. A later Close retries the original Release exactly once and
completes the parent.

This is regression coverage only; no production behavior was changed.

## Validation

- Test commit: `546ea618a59e4bc33947f3eca4d9cd0274f7cde5`.
- No commit-specific GitHub Actions run was visible immediately after commit.
- No local Go test execution is claimed. The test remains unverified until
  focused and full Go 1.23 validation completes with usable runner output.

## Next

- Run the new regression together with the parent/child retry and child
  creation race tests under `go test -race`.
- Continue the exported lifecycle API audit, keeping retry ownership and
  admission boundaries explicit.
- Do not broaden Environment or EvaluationContext concurrency guarantees
  beyond the documented lifecycle contract.
