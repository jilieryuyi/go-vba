# Real STA event callback and connection-point teardown — 2026-12-11

## Change

Added `TestNativeAutomationConnectionPointLifecycleDuringSTAEventCallback` in `internal/runtime/automation_connection_point_windows_test.go`.

The regression creates a real `NativeAutomationSTA`, binds the native event sink to that apartment, and drives native `Invoke` from a separate goroutine. While the callback is in flight, the handler performs `Unadvise` and connection-point `Close` reentrantly on its owning STA. The test then closes the sink owner from the test goroutine and verifies the in-flight Invoke reference alone keeps the sink registered until callback completion.

It also records the Windows thread IDs for Advise, Unadvise, and connection-point Release and requires all three to match the source STA thread.

The connection-point and IDispatch vtable calls remain controlled test seams; this is real STA scheduling/lifecycle coverage, not validation against an external Office server or a real COM connection-point implementation. It does not yet exercise a failed ByRef cleanup retained across Unadvise/STA teardown.

## Commits

- Lifecycle regression: `0940dbf79bbd24420a61b9b77c0228337ac50563`.
- Import correction: `7e0078a8f99bddd74c84001f42f3eb5f82ada38f`.
- Failure-reporting hardening: `921cf07fc9b598b1d242b8985fa21443908257f6`.
- Route the test callback through the same synchronous STA dispatch helper used by `NativeAutomationEventSource`: `96c7accb5899d52a10f82d9522cd83c1e9735fa6`.
- Bind the sink through its synchronized `setApartment` API rather than directly mutating registry state: `0fa43b4e84e4bce2e0fecc4e86c4482e0d0ff4b9`.

## Validation

Actions run #22802 (`48709493171`) and its failed-job rerun both completed with the Go and Windows jobs failed, but the Jobs API returned `steps: null` and `logs_url: null` on both attempts. The next code commit triggered run #22811 (`48709849666`), which failed both jobs with the same empty-step/no-log response. No runner command execution is evidenced; the failures are non-diagnostic. No workflow run or commit status is currently visible for the final fixture-setup commit `0fa43b4e84e4bce2e0fecc4e86c4482e0d0ff4b9`. The previous observed run #22792 (`48708439205`) completed both Go 1.23 jobs as failures, but the Jobs API returned `steps: null` and `logs_url: null`. This is not evidence that formatting, compilation, or tests ran. No local Windows Go execution is available in this environment. The new regression is committed but **unexecuted and unverified**; no pass is claimed.

## Next

- Obtain actionable Windows Actions logs and run this focused regression.
- Exercise failed ByRef resource cleanup retained while Unadvise and connection-point close are attempted; verify teardown refuses to discard pending cleanup and can be retried on the owning STA.
- Run the complete Windows native and Go 1.23 format/test/race/vet matrix before marking the lifecycle workstream verified.
