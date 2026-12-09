# ByRef recovery preserves earlier failed task states

Date: 2026-12-09

Fixed a queue-state regression in panic cleanup. A retry pass can encounter an ordinary callback error, mark that task Failed, and later encounter a panic in another task. Previously panic cleanup reset every selected non-panicking task to Pending, incorrectly downgrading the earlier Failed task while leaving its lastError and failureKind populated.

The recovery pass now tracks which task callbacks have actually been attempted. Panic cleanup returns only selected, not-yet-attempted tasks to Pending; earlier failed tasks retain Failed and their diagnostic metadata; the panicking task remains Failed/Panic; completed tasks are removed; unrelated and concurrently appended tasks remain untouched.

Regression coverage is in class_byref_recovery_panic_aggregation_test.go, which checks errors.Is/errors.As, all three task states, no execution of the tail task, and successful subsequent retry.

CI must execute the interpreter and race suites before this change is considered verified.
