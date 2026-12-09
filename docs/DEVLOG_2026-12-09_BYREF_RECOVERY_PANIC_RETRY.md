# ByRef recovery panic retry regression

Date: 2026-12-09

## Change

Added `TestByRefRecoveryPanicRetainsTaskClearsGateAndKeepsDisposeBlocked` to `internal/interpreter/class_byref_recovery_lease_release_retry_test.go`.

The fake Host reference panics on its first restore write and succeeds on the next attempt. The regression asserts:

- The panic is converted to a returned recovery error rather than escaping.
- The in-flight task remains queued with Failed/Panic state and no false restore-completed marker.
- The recovery-active gate is cleared, demonstrated by a subsequent retry being able to enter and complete.
- Dispose remains blocked while the panic-retained obligation is pending.
- A later retry completes the restore exactly once more, removes the task, and permits Dispose.

This is test coverage for the existing panic-recovery path; no production runtime code changed.

## Commit

- Code: `d23a01ec66b2f5ff4fb497e16ed7f64b0b37ff6b`

## Validation

No Go test execution is confirmed. Run gofmt, the two serialization/panic tests repeatedly, race detection, the full suite, and vet when a working Go environment is available.
