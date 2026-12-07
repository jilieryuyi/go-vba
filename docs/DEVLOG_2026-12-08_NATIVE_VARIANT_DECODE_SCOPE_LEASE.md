# 2026-12-08 — Lease borrowed native VARIANT during decode

## Finding

The SAFEARRAY decoder now holds a caller-scope lease across bounds inspection and the complete element traversal. The scalar/interface decoder, however, could also be called directly with a borrowed `*nativeVARIANTARGLayout` and a caller-owned `AutomationResourceScope`.

Before this change, `automationValueFromNativeVariantWithScope` read the VARIANT union and could copy a BSTR or AddRef an interface without pinning that scope. A concurrent `scope.Close()` could therefore clear the source VARIANT while the decoder was still reading its payload.

## Change

- When a non-nil scope is supplied, acquire `scope.BeginUse()` at the start of `automationValueFromNativeVariantWithScope`.
- Keep the lease through scalar/BSTR reads, interface AddRef, nested SAFEARRAY decode, validation, and any decoded-reference cleanup registration.
- Preserve the existing unscoped helper behavior for callers that explicitly pass no scope; this change does not claim that an arbitrary borrowed pointer is safe without an owner.

## Regression

Added `TestNativeVariantDecodeHoldsScopeLeaseAcrossBorrowedPayloadRead`:

- A test BSTR length-read seam blocks the decoder after it has entered the payload-read path.
- A concurrent scope Close is started while the decoder is blocked.
- The test asserts that source `VariantClear` has not run during the active read.
- After the read is released, the decoder returns the copied string, scope Close completes, and the source VARIANT is cleared exactly once.

## Verification

- Production commit: `2b073f822e214bf913ec181a9fce0f7c7b19a06f`.
- Test commits: `23b3ddbd17026492444527170234efef1796a7d6`, `ef8865491a0c21cf9b56bf0674e4b67afa7d59aa`.
- No Go command was run in this environment. Windows/amd64 compilation, gofmt, focused test, full test suite, race detector, and vet remain unverified.
- Latest observed Actions run `47887449518` had no executable runner steps. This is not a source-level pass or failure.

## Next audit

Inspect every function that accepts a borrowed native VARIANT/SAFEARRAY pointer and a caller scope. Ensure the lease begins before the first native memory read and remains active until all newly acquired references and temporary cleanup callbacks are durably registered. Pay particular attention to nested array/interface conversion and error paths.
