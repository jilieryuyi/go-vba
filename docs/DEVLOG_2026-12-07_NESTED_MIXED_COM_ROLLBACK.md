# Nested mixed COM-reference rollback in SAFEARRAY decoding

Date: 2026-12-07

## Change

Added a Windows/amd64 regression test for partial decoding of a three-element outer `SAFEARRAY(VARIANT)`:

1. Element 0 is a `VT_DISPATCH` object.
2. Element 1 is a nested `SAFEARRAY(VARIANT)` containing a `VT_UNKNOWN` object.
3. Element 2 uses an unsupported nested-array VARTYPE and forces decoding to fail.

The test injects an independent first-Release failure for each COM object. It verifies both interface references are acquired, both failed rollback obligations remain retryable, the call scope retries each Release, all three temporary VARIANTs are cleared exactly once, and repeated scope closure does not repeat cleanup.

This expands regression coverage across nested arrays and mixed IDispatch/IUnknown wrappers. It does not change production behavior.

## Verification

Test commit: `84ee1a109ae522b85de7b75c2a6abf3de8b2b74e`.

Windows/amd64 execution is pending. No test pass is claimed.
