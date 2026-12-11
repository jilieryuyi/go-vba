# GoVBA continuation — reject foreign COM event sink lease releases

Date: 2026-12-11

## Change

Added `TestNativeAutomationEventSinkRejectsForeignTemporaryRelease` to
`internal/runtime/automation_event_sink_windows_test.go`.

The regression creates two independent native event sinks, acquires a
temporary AddRef lease from the first, and deliberately submits that pointer
to the second sink's `ReleasePointer`. The second sink must reject the
foreign pointer without changing the first sink's native COM reference count
or its outstanding-lease bookkeeping. The test then balances both sinks'
ownership and verifies that the first native sink registration is removed.

This covers the pointer-ownership guard added to `ReleasePointer`; the
existing duplicate-release regression covers the zero-outstanding boundary.

## Validation

The test is committed but has not been executed in this editing pass. The
latest GitHub Actions run still fails before runner allocation
(`runner_id=0`, empty runner name, and `steps=[]` for both Linux and
Windows jobs). This provides no compilation or test evidence.

Required validation remains formatting, focused Windows event-sink tests,
the full Go suite, race detector, vet, Windows amd64/arm64 cross-compilation,
and native Windows Automation tests on an assigned runner. No pass is claimed.

## Commit

- `b80d4768c63fd1fff3ba09d49de6c50bdfe665e6` — reject foreign event sink lease releases.
