# GoVBA continuation — serialize temporary COM sink Release and Close

Date: 2026-12-11

## Change

Added `TestNativeAutomationEventSinkSerializesConcurrentTemporaryReleaseAndClose`
to `internal/runtime/automation_event_sink_windows_test.go`.

The test blocks the first temporary native Release after `ReleasePointer`
has reserved its lease. While that callback is in flight, a duplicate
`ReleasePointer` must be rejected, the native release callback must still
have exactly one invocation, and `Close` must refuse teardown without
clearing the sink pointer. After the callback resumes, the lease is released
exactly once and Close succeeds with the native registry empty.

This covers the active-release interval, complementing the existing tests
for outstanding leases, duplicate release after completion, foreign-sink
pointer rejection, and retry after native Release failure.

## Validation

Committed regression coverage; not executed in this editing pass. The
repository's latest observed Actions jobs still fail before runner assignment
(`runner_id=0`, empty runner name, `steps=[]`). No Go compiler, test,
race, vet, or Windows-native result can be inferred from those runs.

Required validation: gofmt, focused Windows event-sink tests, full Go tests,
race detector, vet, Windows amd64/arm64 cross-compilation, and native Windows
Automation tests after a runner is assigned.

## Commit

- `066591c9e586827059e971f0246e09f570cc2b5c` — serialize temporary Release and Close.
