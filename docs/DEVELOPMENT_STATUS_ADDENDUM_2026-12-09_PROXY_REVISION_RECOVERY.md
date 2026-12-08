# Development status addendum — proxy failure revision recovery

Date: 2026-12-09

## Change

Extended `TestEnvironmentProxyWriteFailureInvalidatesPendingAutomationByRefSnapshot` in `internal/interpreter/environment_automation_byref_integration_test.go`.

The regression now verifies the complete revision lifecycle:

1. An Automation ByRef snapshot is bound at revision 0.
2. A Proxy/Host setter returns an error after assignment preflight.
3. The older Automation write-back is rejected without creating compensation work.
4. The Environment snapshot reports revision 1, proving the failed callback attempt invalidated the old snapshot.
5. A fresh Automation binding captures revision 1 and can successfully write back after the Host setter becomes available again.

This distinguishes stale-snapshot rejection from permanent reference invalidation. A failed proxy write invalidates older work, but does not poison future invocations.

## Commit

- `c27be89144eb6a52f69a298c2df217c3ab442f77` — test(interpreter): verify proxy revision recovery after failure

## Verification

The change is committed to `main`. Go tests, race detector, vet, and Windows native Automation tests have not been executed in this session. The previous Actions run failed before exposing step summaries; that result is not evidence of a source test failure.
