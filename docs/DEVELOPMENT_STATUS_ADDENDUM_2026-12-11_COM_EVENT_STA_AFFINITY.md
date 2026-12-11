# COM event callback STA affinity — 2026-12-11

## Finding

The native event sink invokes its Go handler synchronously on the thread entering IDispatch::Invoke. The event source owns a dedicated NativeAutomationSTA, but the subscription adapter previously called dispatchNativeAutomationEvent directly. That meant interpreter-facing event work relied on the COM source always entering the sink on the intended STA. The STA executor already provides the required synchronous, reentrant-safe dispatch boundary.

## Change

- NativeAutomationEventSource now routes each sink callback through dispatchNativeAutomationEventOnApartment.
- The helper validates its apartment and handler, then uses NativeAutomationSTA.Do to execute argument mapping and the interpreter handler on the source object's owning STA.
- Do runs inline for callbacks already on the STA, avoiding self-deadlock, and synchronously marshals callbacks arriving from another thread.
- Dispatch remains synchronous. The native Invoke stack stays alive until the callback returns, so VT_BYREF pointers and their AutomationResourceScope cleanup remain valid through handler execution and write-back.
- A closed STA rejects the callback without invoking the handler.

## Regression tests

Added Windows/amd64-only tests for:
1. Dispatch from a non-STA goroutine executes the handler on the owning STA.
2. Reentrant dispatch already on the STA executes inline.
3. Dispatch after STA shutdown returns ErrNativeAutomationApartmentClosed and does not invoke the handler.

## Commits

- Implementation: `993c34e6a0ee930553fd9448f5a2b61e55bbb5b6`.
- Windows STA-affinity regressions: `8502f1fb0714ee20a2567480dcd23a16022ab4d8`.

## Validation

Push workflow run `48703924792` (#22726) completed with both Go 1.23 jobs failed. The Jobs API returned `steps: null` for both jobs and no job log URLs. This provides no evidence that checkout, Go setup, formatting, compilation, tests, race detection, vet, or Windows native tests executed. No pass is claimed.

No local Go execution was available in this session. The following remain unverified: gofmt, Windows cross-compilation, focused STA dispatch tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and native Windows Automation.

## Next

- Audit COM event sink callback lifetime while Unadvise races an in-flight Invoke; verify the in-flight sink reference prevents state release until handler and ByRef resource cleanup finish.
- Add deterministic tests for Unadvise racing an in-flight callback, including callback error and panic paths.
- Restore actionable CI execution evidence and run the complete quality matrix before marking this change verified.
