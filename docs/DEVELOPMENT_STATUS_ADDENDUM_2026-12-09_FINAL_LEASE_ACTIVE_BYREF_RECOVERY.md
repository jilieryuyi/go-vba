# Development Status Addendum — 2026-12-09: Final Lease Release During Active Host ByRef Recovery

## Change

Added `internal/interpreter/class_instance_lease_active_byref_recovery_test.go`.

The regression test exercises the overlap between two independently retryable lifecycle operations:

1. A class instance has a retained Host ByRef compensation task.
2. The compensation retry enters its Host reference `Write` callback and remains active.
3. Two independent object-reference leases are held; the non-final lease is closed while the callback is still running and must release normally without starting disposal.
4. The final object-reference lease is then closed while that callback is still running. It must return `ErrClassInstanceByRefRecoveryInProgress`, retain the lease as a retry handle, and leave the instance fields and one-shot `Class_Terminate` callback untouched.
5. After the Host restore completes, retrying the same final lease must dispose the instance, invoke `Class_Terminate` exactly once, and remain idempotent.

The test also checks the intermediate reference count, the committed final decrement, and that neither retry nor idempotent close decrements the count twice.

## Lifecycle invariant covered

A final lease release may commit its reference decrement before disposal can proceed. If Host ByRef recovery is active, disposal must stop before user termination code or field teardown. The lease remains retryable; after the recovery queue drains, a subsequent close completes disposal without replaying the decrement or termination callback.

This is a focused regression test, not evidence that all lifecycle interleavings are covered.

## Validation status

The GitHub Actions run for the initial test commit `42e1d63d12adbe884ba976956334af59d33912bf` is run `48334438932`. The expanded two-lease test commit `475b39e58cf019178e7cef2c32bf2ecdda6b9e7d` triggered run `48334874794`. Both runs failed before runner allocation: Linux and Windows each report `runner_id: 0` and zero executed steps. Therefore no Go formatting, unit, race, or vet step ran. This is an infrastructure/runner-startup blockage; it is not a passing test result or a code-level test failure.

## Next work

- Execute the new regression and the interpreter lifecycle suite on a functioning Go 1.23 runner.
- Add the complementary case where recovery finishes just before the final lease attempts disposal, and verify no false-positive in-progress error or lost wakeup.
- Continue auditing disposal admission and retry semantics across active procedure invocations, WithEvents commits, and Host ByRef recovery.
