# ByRef partial SAFEARRAY decode cleanup — 2026-12-11

Added a Windows/amd64 regression that exercises the actual ByRef snapshot path, not only the standalone SAFEARRAY decoder or a NULL descriptor.

The test builds a VT_ARRAY|VT_VARIANT|VT_BYREF VARIANTARG whose SAFEARRAY mock returns a valid VT_DISPATCH element first and an unsupported VARTYPE second. The first element acquires an independent IDispatch wrapper. Its first Release is injected to panic, which the native callback boundary converts into a cleanup error. The test then verifies that copyNativeAutomationEventByRefArgument returns the reference together with the decode error, that the COM reference count still reflects the retained lease, and that reference.close retries the pending release successfully and is idempotent.

Test: TestNativeAutomationEventByRefPartialSafeArrayDecodeRetainsFailedInterfaceRelease
Commit: c6e19f59d0bd5b894882cc0bced9cdfebb35c770.

Validation: Actions run #22777 (48707301667) completed failure for both Go 1.23 jobs, but the Jobs API reports steps=null and no per-job logs URLs. This does not establish that checkout, formatting, compilation, or tests ran. No local Windows Go execution is available. The regression is authored but unverified.

Next: cover the full native Invoke callback with a ByRef SAFEARRAY partial-decode failure, including HRESULT behavior, owning-STA queue retention, and successful retry before event source teardown. Also continue investigating the Actions runner provisioning failure; do not classify empty-step failures as code failures or passes.
