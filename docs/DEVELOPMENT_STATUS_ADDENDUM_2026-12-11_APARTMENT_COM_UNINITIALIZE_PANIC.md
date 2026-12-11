# STA/MTA COM uninitialization panic propagation — 2026-12-11

## Findings

The STA worker sends the shutdown task result before its deferred COM teardown runs. If `CoUninitialize` panics after that successful task result, the worker's recovery boundary records a terminal error and closes `done`, but the old `NativeAutomationSTA.Close` returned nil without observing the terminal error.

MTA already waits for `done` and reads `terminalErr`. This behavior was retained and made directly testable with a dedicated uninitialization hook.

## Changes

- STA `Close` now reads and returns `terminalErr` after the worker's done signal.
- Added `nativeSTAUninitializeCOMCall` and `TestNativeAutomationSTACloseReportsCOMUninitializePanic`.
- Added `nativeMTAUninitializeCOMCall` and `TestNativeAutomationMTACloseReportsCOMUninitializePanic`.
- Both regressions assert that Close surfaces the typed worker-panic sentinel and subsequent Do calls are rejected.

## Commits

- STA implementation: `58d5ce09fc638271f34f6b80e2d64354f5b9ba2b`
- STA regression: `49419a694e1dd6c01e9c335d39a2a2b810fab4c8`
- MTA test seam: `c9b5bace809551d617b1534341f53c6c0dc321ba`
- MTA regression: `c96b0c86ee11133b49a11424bf83bdbb08c0dba3`

## Validation boundary

The available Actions runs continue to fail before exposing job steps or logs. For example, run #23193 (`48745673936`) reports both Go 1.23 jobs as failed with `steps: null` and no log URLs. This does not establish a source-level test failure, nor does it establish that any Go command executed.

No Windows native test, Linux test, race, vet, or cross-compilation pass is claimed. Required validation remains:

1. Windows amd64 native STA/MTA tests.
2. Linux `go test ./...`, `go test -race ./...`, and `go vet ./...`.
3. Windows amd64/arm64 cross-compilation.
4. Inspect actual runner logs before classifying any source failure.

## Next

Audit the STA/MTA worker panic boundaries and shutdown ordering for remaining accepted-task completion or terminal-error visibility gaps. Keep global test-hook mutation non-parallel unless the hooks are converted to per-instance injection.

## Follow-up CI evidence

After the MTA seam and both apartment regressions were committed, Actions run #23198 (`48745841739`) was created for the documentation handoff commit. Both jobs failed in approximately one second with `runner_id=0`, empty `runner_name`, and `steps=[]`. This is runner-allocation evidence, not a Go compiler or test result. The same pattern recurs across runs #23189–#23198.

