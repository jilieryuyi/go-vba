# Recursive SAFEARRAY(VARIANT) decoding

Date: 2026-12-07

## Change

Added a Windows/amd64 regression test for recursive decoding of a native `VARIANT` containing `SAFEARRAY(VARIANT)`, whose sole element is itself another `SAFEARRAY(VARIANT)`. The test drives the native bounds and element API seams and verifies both dimensions' non-zero/negative lower bounds, nested VARTYPE preservation, scalar payload decoding, and cleanup of both temporary VARIANT copies through the shared resource scope.

The production decoder already recursively dispatches nested array elements through `automationValueFromNativeVariantWithScope` and `automationValueFromNativeSafeArray`; this change locks that behavior down with an end-to-end boundary test rather than duplicating the decoder.

## Verification

Test commit: `d54944158d0bb4b8b65cb093341fbe002d5756d1` (import adjustment: `85e029185bc565973328c72d8b7a786c4f717672`). Windows/amd64 execution is pending; no test pass is claimed.
