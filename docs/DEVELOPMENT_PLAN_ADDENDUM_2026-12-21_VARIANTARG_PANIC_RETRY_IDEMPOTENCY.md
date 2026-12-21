# 2026-12-21 — VARIANTARG buffer panic-retry idempotency

## Incremental plan

- [x] Audit `NativeAutomationVariantArgBuffer.Clear` reverse-order cleanup and per-slot ownership bookkeeping.
- [x] Extend the existing `TestNativeAutomationVariantArgBufferContinuesAfterVariantClearPanicAndRetries` regression to call `Clear` once more after successful retry.
- [x] Assert the completed buffer performs no additional `VariantClear` calls after the retry has cleared the previously panicking slot.
- [x] Keep coverage in `internal/runtime/automation_variant_windows_test.go`; add no test file.
- [ ] Run the focused Windows VARIANTARG tests on a real Windows runner.
- [ ] Obtain runner-backed Windows Vet/checkptr, Linux full/race/Vet, and Windows amd64/arm64 cross-compilation results.

## Progress

Implementation and regression assertions: **4/6 items complete (about 67%)**. Runner-backed validation is outstanding; no test pass is claimed.

The regression specifically exercises the panic path (as distinct from an HRESULT failure): Clear continues processing other slots, retains only the panicking slot, retries that slot successfully, and then must remain idempotent on subsequent Clear calls.

## CI

- Code commit: `f52adb70d920b28e2ea0ec70b3546b748a2c70a1`.
- Latest observed Actions runs have remained pending/queued without jobs or were cancelled. This is treated as runner/queue unavailability, not as a code failure or passing validation.
