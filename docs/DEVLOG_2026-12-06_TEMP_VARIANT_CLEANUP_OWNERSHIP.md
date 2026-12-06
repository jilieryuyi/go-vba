Date: 2026-12-06

# Temporary SAFEARRAY VARIANT cleanup ownership

## Problem

The Windows SAFEARRAY adapter creates stack-local VARIANTARG values when inserting an element with SafeArrayPutElement and retrieving an element with SafeArrayGetElement. A failed VariantClear previously returned an error but left no durable owner responsible for retrying the native resource release.

## Changes

- Added a temporary VARIANT cleanup helper that routes through the injectable variantClearCall seam and keeps the native value alive through the call.
- SAFEARRAY insertion now registers each temporary VARIANT cleanup with the caller's AutomationResourceScope before attempting cleanup. A failed clear remains pending in that scope and is retried when the enclosing Automation call closes its resources.
- SAFEARRAY element reads now create a dedicated cleanup scope for the returned VARIANT. If immediate cleanup fails, the SAFEARRAY retains that scope and retries it from Close.
- SAFEARRAY close attempts pending temporary VARIANT cleanup before destroying the SAFEARRAY, and preserves failed cleanup scopes for another Close attempt.
- Added a Windows/amd64 regression that injects one failed temporary clear, then verifies Close retries the same VARIANT address exactly once before destroying the array.

## Verification

- Commits: b94e04b1 (implementation), b41b2d7b (regression test).
- GitHub Actions status must be checked for the latest commit. No local Windows execution is available in this session.
- A successful CI run is required before this change can be marked verified.

## Remaining work

- Add insertion-path coverage proving a failed temporary clear remains owned by the enclosing scope and is retried on scope close.
- Review all native VARIANT creation paths for stack-local values whose cleanup can fail without a durable owner.
- Keep Windows Automation ownership separate from the portable VBA Variant model and from the existing Go Office kernel.


## Insertion-path regression

- Added a Windows/amd64 integration regression that uses a real one-element SAFEARRAY(VARIANT), injects one failed VariantClear for the stack-local insertion value, and verifies the enclosing AutomationResourceScope retries the same cleanup before destroying the SAFEARRAY.
- Test commit: 747dbe6a. This complements the element-read retry test.
- CI status: [{"id":47596738292,"status":"queued","conclusion":null,"run_number":9484}]. Jobs with null steps/log URLs remain unverified; no local Windows run was performed.


## CI result for insertion-path regression

- Workflow run 47596738292 (run 9484) completed with failure in both Go 1.23 jobs. The Jobs API returned steps=null and logs_url=null for both jobs. The failure is unclassified: available evidence does not show whether a runner started or whether formatting/tests executed.
- The insertion-path regression and the preceding Windows temporary-cleanup tests remain unverified. No source failure or pass should be inferred from this run.
