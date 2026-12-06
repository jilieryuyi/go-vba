# Native Invoke lease release on failure paths

Date: 2026-12-07

## Change

Added `TestInvokeNativeAutomationDispatchReleasesScopeLeaseOnFailure` to the Windows/amd64 native Automation test suite.

The regression exercises two distinct failure boundaries after the call has acquired its scope lease:

- The dispatch vtable has no `IDispatch::Invoke` entry, so the function exits before entering the syscall.
- The native Invoke seam returns `E_FAIL`, so the function exits through the HRESULT/EXCEPINFO error path.

Both cases assert that the error is reported, the expected number of native calls occurred, and a subsequent `scope.Close()` completes promptly with no resources left behind. This complements the blocking-success test: lease lifetime is now covered for normal completion and representative early/late error exits.

## Verification

The test is committed but has not been run on Windows/amd64 in this environment. No test pass is claimed.
