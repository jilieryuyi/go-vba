# Event Sink in-flight panic and final-release regression — 2026-12-11

## Lifecycle behavior under test

The native Event Sink pins its state with a temporary COM reference at the beginning of `IDispatch::Invoke`. The pin is released by a defer, not by the user handler. Therefore a concurrent owner-side `Close` may release the sink's base reference while Invoke is active, but the state and native allocation must remain registered until Invoke unwinds.

This is especially important when the handler panics: the outer COM callback boundary converts the panic to an HRESULT/EXCEPINFO, while the Invoke temporary reference must still be released exactly once.

## New regression

Added `TestNativeAutomationEventSinkInvokePanicReleasesTemporaryReferenceAfterClose`:
- Starts a native Invoke handler and blocks it at a deterministic synchronization point.
- Closes the owner-side sink while Invoke is in flight.
- Verifies the registry retains exactly the temporary Invoke reference.
- Releases the handler to panic.
- Verifies Invoke returns E_FAIL with panic details in EXCEPINFO.
- Verifies the sink state is removed after the deferred temporary reference release.

Test commit: `158b50e32fae9780fe17c41e5d4267b7d068b637`.

## Validation status

The test is committed but has not been executed locally. Existing workflow API responses have not exposed job steps/logs, so no passing result is claimed. Run gofmt, Windows amd64 compile/tests, full Go tests, race detector, and vet when CI execution evidence is restored.

## Next

Exercise the complete connection-point lifecycle with a real in-flight callback: successful Unadvise, sink owner Close, callback completion, and final release. Include handler error and ByRef cleanup failure paths, not only panic. Then return to broader VBA language compatibility work.
