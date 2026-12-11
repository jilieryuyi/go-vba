# GoVBA continuation — event Invoke lease cleanup on handler failure

Date: 2026-12-11

## Change

Added `TestNativeAutomationConnectionPointUnadviseDuringInvokeReleasesLeaseAfterHandlerFailure` to the Windows/amd64 connection-point regression suite.

The test exercises both a returned handler error and a handler panic. In each case it:

1. Starts a native event Invoke and blocks inside the handler.
2. Successfully Unadvises the connection-point subscription while Invoke is still active.
3. Closes the sink owner's initial reference.
4. Verifies the Invoke-scoped temporary COM reference is the only remaining reference.
5. Resumes the handler and verifies Invoke returns E_FAIL.
6. Verifies the native sink registry entry is removed after callback unwinding.
7. Closes the now-unsubscribed connection point.

This complements the existing successful in-flight Unadvise test by covering both failure exits from the event handler.

## Validation

The regression is committed, but has not been executed in this pass. The latest Actions runs continue to fail before runner assignment (runner ID 0, no job steps). No test-pass claim is made.

Required: gofmt, focused Windows/amd64 test, complete Go tests, race detector, vet, Windows amd64/arm64 cross-compilation, and native Windows CI.

## Next

Inspect the runner-allocation failure independently of code validation. Once a runner is available, run this regression and the complete validation matrix. Continue with ByRef cleanup-failure behavior while Unadvise and Invoke overlap.
