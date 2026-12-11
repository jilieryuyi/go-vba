# ByRef snapshot conversion failure lease retention — 2026-12-11

A further audit found an ownership hole in copyNativeAutomationEventByRefArgument: when Read failed after acquiring one or more SAFEARRAY/interface element leases, the helper closed the reference internally and returned nil. If that close itself failed, nativeEventInvokeCore never received the reference and could not put it on the owning-STA retry queue.

The helper now returns the reference alongside the conversion error. nativeEventInvokeCore already appends every non-nil reference before processing the error, so its deferred cleanup owns the final close and queues failed releases. This covers both partial SAFEARRAY snapshots and interface snapshots without dropping their resource owner.

Added TestNativeAutomationEventByRefSnapshotFailureReturnsLeaseForFinalCleanup using a VT_ARRAY|VT_VARIANT|VT_BYREF argument with a NULL SAFEARRAY pointer. It asserts the conversion error still returns a lease and that the caller can close it.

Commits: implementation 52ae3dda08766d9da5ac10d9e98a4d0458674ed6; regression 46674ef5efffd9e4a7ed8992c85823eb869c1f95.

Validation: no workflow run is currently visible for the regression commit; no local Windows Go execution is available. This test is authored but unexecuted. Do not claim formatting, compilation, test, race, vet, or native Windows validation passed.

Next: add a partially populated SAFEARRAY fixture with at least one successfully acquired interface lease followed by a failing element, inject a Release failure, and verify the lease is queued and retried on the source STA before teardown.
