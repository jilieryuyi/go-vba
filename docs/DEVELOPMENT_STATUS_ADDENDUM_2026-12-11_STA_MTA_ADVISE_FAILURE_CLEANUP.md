# GoVBA — STA/MTA failed Advise cleanup propagation

Date: 2026-12-11

## Coverage added

Added a shared integration fixture and two Windows/amd64 tests:
- `TestNativeAutomationSTAAdviseEventSinkFailurePreservesApartmentCleanup`
- `TestNativeAutomationMTAAdviseEventSinkFailurePreservesApartmentCleanup`

The fake native Advise writes a nonzero cookie, takes the connection-point sink reference, and returns E_FAIL. The public STA/MTA `AdviseEventSink` wrappers must:
1. Return the error without pretending that a live subscription was returned.
2. Preserve `NativeAutomationAdviseError` through the `errors.Join` wrapper.
3. Preserve the cleanup subscription and cookie for the caller.
4. Balance the temporary identity-safe sink lease despite failed Advise.
5. Allow the caller to Unadvise through the originating apartment wrapper.
6. Release the connection-point sink reference and leave only the sink owner reference before final close.

Commit: `a6a5822412b6a018724c0d8c19f2675c2b41b13e`.

## Validation status

The source and test files were read back after commit. This is source-level verification only.
No gofmt, compilation, test execution, race test, vet, or Windows native COM result is claimed.
The latest GitHub Actions jobs still fail before runner allocation (runner ID 0 and zero steps).

## Apartment-bound cleanup retry API

Added `RetryAdviseCleanup(*NativeAutomationAdviseError)` on both
`NativeAutomationSTA` and `NativeAutomationMTA`. These helpers route the
retained cleanup subscription through the originating apartment's
`UnadviseEventSubscription` path, rather than asking callers to invoke the
error's low-level `RetryCleanup` directly on an arbitrary thread.

The STA/MTA failure-path tests now exercise these apartment-bound helpers.

Implementation commit: `1eaeda3fc78de87b4fe92d35ddfdf4cc64a4616a`.
Test update: `7a542258d73c8d22a86acafcc8f4f62d482249c6`.
