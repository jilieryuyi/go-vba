# Invoke result SAFEARRAY descriptor validation — 2026-12-06

## Change

- Changed `automationValueFromNativeSafeArray` to use the shared `readNativeSafeArrayBounds` path instead of issuing direct `SafeArrayGetDim`, `SafeArrayGetLBound`, and `SafeArrayGetUBound` calls.
- Invoke-result decoding now applies the same rank, HRESULT, inverted-bound, and portable dimension-order checks as direct SAFEARRAY access.
- The decoder also uses the existing injectable call seams, so descriptor failures can be tested without relying on a live COM SAFEARRAY.
- Added Windows/amd64 regression coverage for lower-bound HRESULT failure, upper-bound HRESULT failure, and inverted bounds. Each case asserts that no element read begins after descriptor validation fails.

## Commits

- `55d22af6` — shared descriptor validation in Invoke SAFEARRAY decoding.
- `387d3df6` — descriptor failure regression tests.

## Validation

The changes are committed to `main`. No local Windows amd64 test run was available in this session. Inspect the workflow run and require actual job steps/logs before classifying the tests as passed or failed. Prior CI runs with `runner_id=0`, `steps=null`, and no job logs remain infrastructure/pre-runner failures, not evidence about source correctness.

## Next

- Run the Windows/amd64 Automation suite and the full Go test suite on a functioning runner.
- Continue the native SAFEARRAY audit: verify zero-element allocation semantics against Windows SAFEARRAY/VBA behavior before changing portable array semantics.
- Keep Office object-model integration in a later Host Adapter to the user's existing Go Office kernel.
