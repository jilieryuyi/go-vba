# STA shutdown retains ownership of failed event ByRef cleanup

Date: 2026-12-11

## Changes

Commits:

- `8591836` — STA Close retries retained event ByRef cleanup before stopping the message pump.
- `3cb6e99` — add a per-apartment pending/in-flight cleanup count helper.
- `19773e8` and `264392b` — add and correct the STA shutdown regression test.
- `3db471d` and `a18b2e5` — add apartment-isolation accounting coverage using independently failing cleanup leases.

Previously, `NativeAutomationSTA.Close` could stop its message pump without first checking callback-scoped event ByRef cleanup retained after a failed COM Release. That could strand native ownership which explicitly requires retry on the owning STA.

Close now checks for queued or in-flight event ByRef cleanup belonging to that apartment and retries it through `Do`. If retry still fails, Close returns the cleanup error and leaves the STA running so the caller can retry. Only after the retained cleanup succeeds does shutdown proceed.

The regression test injects repeated Release failures and checks that:
- the first cleanup fails and is retained;
- the first Close retries and still fails;
- the STA remains operational after the failed Close;
- a subsequent Close retries successfully;
- no ByRef cleanup remains associated with the apartment after shutdown;
- new Do calls are rejected after successful Close.

## Validation

Changes are committed to main but have not been executed locally. CI status must be checked independently; no test or race-detector pass is claimed.

Required checks: gofmt, focused Windows/amd64 STA and ByRef cleanup tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, Windows amd64/arm64 cross-compilation, and native Windows Automation tests.

## Follow-up

Review the event source shutdown contract and ensure callers unsubscribe/close sinks and connection points before closing the STA. Then continue the VBA `WithEvents` binding integration.
