# COM Release panic recovery and scope ownership

Date: 2026-12-07

## Changes

- `releaseNativeAutomationInterface` now converts a Go panic from the native Release call hook into an error and always keeps the interface pointer alive through recovery.
- When Release reports an error, each typed wrapper's existing Close path clears its in-flight `closing` flag while retaining the pointer and ownership obligation. A later Close can retry.
- Panic errors preserve an error-valued panic cause with `%w`, so callers can use `errors.Is` / `errors.As`.
- Added Windows/amd64 regressions for IUnknown, IDispatch, and generic interface wrappers:
  - Release panic followed by successful retry; pointer remains owned after the failed attempt and is zeroed after success.
  - A reference cannot be registered with two resource scopes; only the original scope owns and releases it.

## Validation

The regressions are build-tagged for Windows/amd64. They are committed but have not been executed in this environment. The latest GitHub Actions jobs have been failing before runner assignment (runner ID zero and no steps), so no test pass is claimed.
