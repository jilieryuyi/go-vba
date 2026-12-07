# 2026-12-07 — Concurrent Commit single-publisher guarantee

## Coverage

Added `internal/runtime/automation_owned_reference_concurrent_commit_test.go`.

Eight goroutines race to commit the same staged Automation reference transaction. The winning Commit publishes the staged value and then blocks in the superseded owner's external Release callback. The remaining contenders must promptly observe the terminal transaction state without waiting for that callback or publishing again.

The regression verifies one publication/version increment, one active Release attempt, explicit rejection of all losing Commit calls, retained cleanup failure and successful retry, and preservation of the committed value after retry.

## Verification

Committed as regression coverage. GitHub Actions has been failing before runner allocation (runner_id=0, zero executed steps); Go test execution remains unverified.
