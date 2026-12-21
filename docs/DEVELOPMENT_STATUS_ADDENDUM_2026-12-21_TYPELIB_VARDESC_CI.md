# TypeLib VARDESC validation and CI checkpoint — 2026-12-21

## Main branch checkpoint

- Branch: `main`
- HEAD at inspection: `31f956c6bc0c83a577faab3fb1a61a902d10c439` (`docs: track VARDESC flag validation`).
- Recent implementation commits:
  - `39aa0f9d`: reject reserved VARDESC VARFLAGS bits while accepting the documented mask `0x1fff`.
  - `378c029d`: grouped regression coverage for documented flags, all documented flags, and reserved bits.
  - `ec12c93b`: enforce VARKIND/constant-value ownership invariants.
- Recent Actions:
  - Run #27227 (ID `50757898122`), source commit `39aa0f9d`: cancelled; no jobs were exposed.
  - Run #27228 (ID `50757926486`), test commit `378c029d`: cancelled; no jobs were exposed.
  - Run #27229 (ID `50757977315`), current HEAD: pending; Jobs endpoint returned an empty list.
- These runs provide no executable test evidence. Do not mark Linux, Windows native, Vet/checkptr, race, or cross-architecture validation as passed.

## Completed implementation

- [x] Reject unknown/reserved `VARFLAGS` bits using the documented Automation mask; preserve `FIMMEDIATEBIND`.
- [x] Keep the regression cases in the existing Windows native TypeLib test module.
- [x] Validate VARKIND discriminants and require a copied constant value only for `VAR_CONST`.
- [x] Preserve existing COM descriptor release scope and avoid creating a separate test file for this increment.

## Remaining work and progress

- [ ] Validate the current main HEAD on an Actions runner that actually creates jobs: Linux full tests, race, Vet; Windows amd64 native TypeLib tests, Vet/checkptr; Windows amd64/arm64 cross-compilation.
- [ ] Continue the constant VARIANT versus declared TYPEDESC compatibility audit. Do not use naive scalar equality: aliases and user-defined enum types need Automation-aware handling.
- [ ] Add focused regression coverage in the existing TypeLib native test file for any confirmed compatibility rule.
- [ ] Continue auditing FUNCDESC/VARDESC early-return cleanup and BSTR/VARIANT ownership only where a concrete unhandled path is demonstrated.

Progress: source-level VARDESC kind/value/flag validation is implemented and has grouped tests; runtime/CI validation remains unverified because recent Actions runs were cancelled or queued without jobs. No CI pass is claimed.

## Follow-up — VARIANT_BOOL canonical encoding audit

- [x] Enforce the Automation `VARIANT_BOOL` canonical encodings in TypeLib scalar-default decoding: `VARIANT_FALSE == 0`, `VARIANT_TRUE == -1`; reject other 16-bit values rather than silently interpreting every nonzero bit pattern as true.
- [x] Add grouped regression coverage in the existing `internal/runtime/automation_typelib_native_windows_test.go` for malformed encodings `1`, `2`, `0x7fff`, `0x8000`, and `0xfffe`; existing true/false canonical cases remain covered.
- [ ] Obtain a real Windows amd64 test execution for the new Windows-only test and run Linux full/race/Vet plus Windows amd64/arm64 cross-compilation.
- [ ] Revisit strictness against supported Automation provider compatibility if CI fixtures or real type libraries demonstrate noncanonical VARIANT_BOOL values in constant metadata; do not silently normalize malformed values.
- Commits: `dade951892a6c0313dba92a696407b9366375861` (decoder), `985b070808549e3e54edd2f88f7ad3fb238b7702` (tests).
- CI: run #27231 (ID `50758351345`) was cancelled; run #27232 (ID `50758359044`) is pending and its Jobs endpoint currently returns no jobs. No execution pass is claimed.
- Progress: implementation and focused regression authored (2/2 source/test tasks); runtime validation remains open.

## Follow-up — CY (VT_CY) scalar-default boundaries

- [x] Audited the signed 64-bit CY scaling/formatting path. The remainder magnitude is bounded by 9999, so negating the remainder is safe even for the minimum int64 input; whole-part division also stays within int64.
- [x] Extended the existing grouped scalar-default table in `internal/runtime/automation_typelib_native_windows_test.go` with positive fraction, zero, minimum int64, and maximum int64 currency encodings. Expected decimal strings preserve exactly four fractional digits.
- [ ] Run Windows amd64 native TypeLib tests and the Linux/Vet/race/cross-compile matrix; the source is Windows amd64 build-tagged, so Linux cannot execute this test directly.
- Commit: `759debc9380fea08477f890fe09434ac92c86a67`.
- Progress: CY boundary regression authored; execution remains pending. No test pass is claimed.

## Follow-up — VT_DECIMAL VARIANT overlay decoding

- [x] Implemented DECIMAL overlay decoding before the generic VARIANT reserved-word checks. The DECIMAL header overlays the VARIANT header: scale/sign occupy the first reserved word, Hi32 occupies the next two words, and Lo64 occupies the first eight data bytes.
- [x] Validate scale (0–28) and sign (0x00 or 0x80), reconstruct the unsigned 96-bit coefficient without floating-point conversion, and emit exact decimal text for the portable `VariantDecimal` model.
- [x] Added grouped tests in the existing Windows amd64 TypeLib test file for integer, fractional, negative fractional, high-word, maximum 96-bit coefficient at scale 28, and invalid scale/sign metadata.
- [ ] Run Windows amd64 native tests and Linux full/race/Vet plus Windows amd64/arm64 cross-compilation. No execution result is available yet; no test pass is claimed.
- Commits: `33845c4e376b9d179beaeedc21cb4c45791a9f56` (decoder), `a00eed9c301be70cfa0478701c8dcbd11bbbf58d` (tests), `7d65cb64dc38465d4065369d63bee4f07efe8d97` (maximum-scale expectation correction).
- Progress: decoder and focused regression source are committed; runtime validation remains open.

## Follow-up — VT_DECIMAL scale preservation and signed zero

- [x] Extended the existing DECIMAL test table to verify that the decoder preserves the declared scale (for example, `1.00` rather than `1`) and normalizes negative zero to canonical decimal text (`0.00`).
- [x] Re-reviewed the 16-byte DECIMAL overlay: `wReserved/VT_DECIMAL` remains in the VARTYPE word, scale/sign occupy the next word, Hi32 spans the following two words, and Lo64 occupies the first eight payload bytes. This matches the current layout representation.
- [ ] Windows amd64 execution and the Linux/Vet/race plus Windows cross-compilation matrix remain outstanding; no CI run is currently associated with the latest push and no test pass is claimed.
- Commit: `5b08104e86f53da4f636d32dece94c7ffde1859c`.
- Progress: scale-preservation and signed-zero regression cases authored; runtime validation pending.

## Follow-up — native VARIANT decoder compile hygiene

- [x] Removed two unused local VARTYPE modifier constants (`vtByRef`, `vtArray`) from `nativeAutomationVariantDefault`. The decoder already rejects all modifier bits via its `0xF000` mask, so these declarations were redundant and would fail Go's unused-local-declaration check.
- [ ] Windows amd64 native compilation/tests and the Linux/Vet/race plus Windows cross-compilation matrix remain outstanding; this change has not yet been validated by CI.
- Commit: `88690b1017b59c41a9d60f8b1a8add0c35569012`.
- Progress: compile-hygiene issue corrected; execution validation pending.

## Follow-up — validate decoded native VARIANT defaults

- [x] Added a validation boundary around native scalar VARIANT decoding. Every decoded value now passes `AutomationValue.Validate()` before it is returned to FUNCDESC/VARDESC metadata readers.
- [x] Added regression coverage for R8 NaN, positive/negative infinity, and OLE DATE values immediately outside the supported calendar range. These values were previously decoded without an error even though the portable Automation value model rejects them.
- [ ] Windows amd64 execution, Linux/Vet/race, and Windows cross-compilation remain outstanding. No CI pass is claimed.
- Commits: `3dd9157da50d2527efcca81e2e35e0c838ff00e7` (implementation), `117ac19278dbcd27fb8ecaee7fc2fdab51032d6a` (tests).
- Progress: validation is now enforced at the native decoder boundary; execution validation pending.
## Follow-up — enum constant representation and BSTR ownership audit

- [x] Added enum snapshot validation: every TKIND_ENUM member must be a VAR_CONST with a present, non-nil signed 32-bit VT_I4 value.
- [x] Added grouped tests for valid signed values, non-constant members, missing/nil values, and incompatible unsigned/string values in the existing Windows TypeLib test file.
- [x] Audited BSTR ownership: GetDocumentation-returned BSTRs are freed in deferred cleanup, including HRESULT failure paths; VARDESC constant BSTRs are copied to Go strings and remain owned by the VARDESC/provider, so they are not independently freed.
- [ ] Windows amd64 native tests, Linux/Vet/race, and Windows cross-compilation remain outstanding. No CI pass is claimed.
- Commits: 91ed077cfbc42a6460b9d3b25b9d994575d3608f (enum validation), afaaae0b7b8a15846d1f45ac31d5be938539343d (tests).
- Progress: enum value representation is validated at the native snapshot boundary; Alias target metadata continues to preserve base type and external library identity. Runtime validation pending.
## Follow-up — enum signed-width boundary coverage

- [x] Extended the existing enum validation table with signed VT_I4 minimum/maximum values and one-beyond-range negative/positive values. This confirms the enum rule includes the 32-bit signed width, not merely the VARTYPE tag.
- [x] Kept the additions in the existing Windows TypeLib test file; no new test file created.
- [ ] Windows amd64 native execution and Linux/Vet/race plus Windows cross-compilation remain outstanding. No CI pass is claimed.
- Commit: 9a07a54370bde77d2e0c9f1499d3a093993ab851.
- Progress: enum kind, presence, payload type, and signed-width cases are now covered in source; runtime validation pending.
## Follow-up — bounded alias resolution

- [x] Added a 128-hop maximum to recursive alias resolution. This bounds stack growth for malicious or malformed acyclic alias chains while retaining existing visited-identity cycle detection.
- [x] Added consolidated provider-resolution tests for a chain exactly at the limit and one exceeding it.
- [ ] Execute Go tests, Linux race/Vet, and Windows native/cross-compilation validation; no CI pass is claimed.
- Implementation commit: 7ebea9de8b72832c10bfecde83a5be943ce5f80e.
- Test commit: 89a11a5dcb2f696f7738dec299e4fa216d4a22b2.
