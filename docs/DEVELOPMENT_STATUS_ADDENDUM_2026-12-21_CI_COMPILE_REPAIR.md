# 2026-12-21 — Main-branch CI compile repair

## Plan and progress

- [x] Inspect the latest main-branch Actions run #26530 and retrieve both Linux and Windows job logs.
- [x] Identify the root causes: duplicate standard/internal `runtime` imports and missing `runtimebridge` alias in root `host_argument_test.go`; malformed nested `GetFileStatement` AST fixture in `internal/semantic/project_test.go`.
- [x] Repair the root test import aliases (`goruntime` for the Go standard library and `runtimebridge` for the internal runtime package); preserve the existing consolidated test file.
- [x] Close the missing `GetFileStatement` composite literal in the existing semantic project test; do not create a new test file.
- [ ] Validate the fixes through the latest main-branch Linux and Windows Actions runs; inspect logs and continue fixing any remaining formatting, vet, test, or cross-compilation failures.
- [ ] Once the compile baseline is clean, resume the existing LP-03 / LP-06 Variant-array, UDT shape, Get/Put cursor, and failure-atomicity coverage tasks.

## Commits

- `984a85c754e597bcfa25c61312346d4127ab8fc1` — disambiguate standard and internal runtime imports in `host_argument_test.go`.
- `2ab5c7473dfcf12c91d5c1513c8cfb29b63f09fc` — repair the nested GetFile AST fixture in `internal/semantic/project_test.go`.

## CI evidence

- Previous HEAD `f39daa14058e79cca3a05782bc8749a68ba8751d`, Actions run #26530: Linux and Windows jobs ran and failed.
- Linux log showed root-package compilation failures from the runtime import collision / missing alias and a malformed struct literal at `internal/semantic/project_test.go:4938`.
- Windows log additionally reported `possible misuse of unsafe.Pointer` in `internal/runtime/automation_variant_windows_test.go`; determine whether these are still present after compile repair and fix only with a semantically safe change.
- Follow-up run #26531 was created for commit `984a85c754e597bcfa25c61312346d4127ab8fc1`; its Windows and Linux jobs were still running at the time this record was written. The subsequent semantic-test repair commit is `2ab5c7473dfcf12c91d5c1513c8cfb29b63f09fc`.
- No validation pass is claimed until the run for the latest HEAD completes with real steps and successful outcomes.

## File and test organization

Both fixes extend existing module-level test files. No new test file was added.

## Follow-up after run #26532

- [x] Linux and Windows formatting completed successfully after the first two source repairs.
- [x] Windows package tests passed after the AST fixture correction.
- [x] The second CI log exposed an alias-replacement overreach: standard-library `goruntime` had also been applied to internal array-argument types. Corrected those references to `runtimebridge` in commit `dc4fa48fbe66c4396d2476f557d42da0882f0d65`.
- [ ] Windows Vet still reports unsafe.Pointer conversions in the Windows-only Automation VARIANT tests (seven sites); the same run's root test compilation had the internal type alias issue above. Review whether these conversions can be replaced with pointer values retained by the tests without weakening checks.
- [ ] Linux test/race/vet/cross-compile stages and the latest HEAD CI run remain pending; no full validation pass is claimed.


## Follow-up after run #26538

- [x] Remove the seven `uintptr`-to-`unsafe.Pointer` conversions previously reported in `automation_variant_windows_test.go`; keep the same cleanup/retry assertions by using address offsets and retained test-owned layout references where available. Commit: `ca9e3aa3db971901383c88dac3b6eebc6a05b061`.
- [x] Windows formatting and Windows native Automation package tests passed on run #26538 for the above commit.
- [ ] Windows Vet remains red. The run reported 417 `possible misuse of unsafe.Pointer` diagnostics across 29 Windows-specific source and test files (including byref, event sink, type library, SAFEARRAY, invoke, dispatch, and marshalled-interface paths). This is broader than the seven VARIANT test sites; audit the pointer/uintptr boundaries by subsystem and retain native ABI correctness. Do not disable the Vet analyzer as a workaround.
- [ ] Linux test/race/vet and Windows cross-compile stages were still running when this update was written. Latest run: https://github.com/jilieryuyi/go-vba/actions/runs/50701340048.


## Follow-up — UDT Random Put preflight and failure atomicity

- [x] Resume LP-03 / LP-06 by auditing the typed UDT Random-record write path.
- [x] Fix `PutFileUDTRecord` to validate the open file, allowed access/mode, configured record length, and 1-based record range before invoking the UDT encoder or host text codec.
- [x] Enforce an exact match between the configured Random record length and the declared UDT layout size; a larger record length must not silently accept a shorter UDT payload.
- [x] Extend the existing `TestRandomFileUDTRecordRequiresMatchingRecordLengthAndType` in `internal/interpreter/vba_udt_layout_test.go` to assert a record-length mismatch leaves file bytes, stream cursor, and Random `Loc` unchanged. No new test file.
- [ ] Validate the change on Linux and Windows Actions runners; inspect formatting, tests, race, Vet, Checkptr, and Windows amd64/arm64 cross-compilation outcomes and repair any confirmed failures.
- Progress: implementation commit `0b4784997c6ba13a64c3c382a0686352878e9374`; grouped regression commit `63c03d1b8489c7cbb1ef750a6c08f4335a6cc5fc`. Main HEAD is the regression commit. Actions Run #27753 is queued with Linux and Windows jobs created but no runner steps yet; no executable validation is claimed.


## 2026-12-21 — UDT Random Get record-range preflight

- [x] Extend the typed UDT Random Get preflight to validate the 1-based record number and VBA Long range before destination traversal or stream access.
- [x] Add a regression to the existing `TestGetFileUDTRecordPreflightsRecordLengthAndDestination` in `internal/interpreter/vba_udt_layout_test.go`: an out-of-range record is rejected even with an invalid destination, and the stream cursor plus prior Random `Loc` remain unchanged.
- [ ] Validate on actual Linux and Windows runners; retain CI acceptance as pending until jobs have nonzero runner IDs and real test steps.
- Progress: source commit `9d141ee014b00c646d7af46c817f15f3f89e3b6d`; grouped regression commit `4057ae58a448c8ed574dfd721b4104aaa68bb41a`. No new test file.


## 2026-12-21 — Typed UDT Random Get decode failure atomicity

- [x] Fix a confirmed cursor/state inconsistency: `GetFileUDTRecord` previously committed Random `Loc` and left the stream at the next record after a complete byte read even when typed UDT decoding then failed (e.g. invalid ASCII fixed-string bytes).
- [x] Snapshot the original stream cursor, last successful Random `Loc`, and incomplete-Get state before reading. On a complete-read decode/shape failure, restore cursor and bookkeeping; if cursor restoration itself fails, still restore bookkeeping and report both failures.
- [x] Extend the existing `vba_udt_layout_test.go` with a two-record regression: a successful first Get establishes `Loc`, a complete but invalid second record fails decode, and cursor plus prior `Loc` remain unchanged.
- [ ] Run focused and full Go tests, race, Vet, Windows native Automation/checkptr, and cross-compilation on actual runners. Current Actions jobs remain queued with no runner steps; no execution pass is claimed.
- Progress: implementation commits `65c6229996ae9d329f3560049b187c0dd5b89485` and `6d800a21553cda47ed1b5a0c7bef66e777d35975`; grouped regression commit `eeb337e8c25a8b06c08d32984b23de0a9ea12d1b`. No new test file.


## 2026-12-21 — UDT Random Put rejected-value state preservation

- [x] Extend the existing `TestRandomFileUDTRecordRequiresMatchingRecordLengthAndType` instead of creating another test file.
- [x] After establishing a pending incomplete-Get state, attempt a typed Random Put with a mismatched UDT declaration and assert it writes no bytes, does not move the stream cursor, does not change Random `Loc`, and does not clear the pending EOF state.
- [x] Source audit confirmed typed UDT encoding happens before `PutFileRecord`; this commit closes a regression-coverage gap rather than changing runtime behavior.
- [ ] Execute the focused test and full Linux/Windows validation on actual runners; current Actions runs remain queued before runner assignment.
- Progress: grouped test commit `cfdc3b17424a02ab236d0528449fb4972089fca5`; no new test file and no runtime source change.


## 2026-12-21 — UDT stream codec top-level array metadata revalidation

- [x] Audited fixed and dynamic nested/multidimensional UDT array descriptor paths, including element-count bounds, descriptor truncation, payload truncation, dimension order, and nested declaration snapshots. Existing validation caps array element counts before allocation and rejects malformed descriptors before publishing decoded fields.
- [x] Extended the existing `vba_udt_layout_test.go` with `TestVBAUDTStreamCodecRevalidatesMutatedTopLevelArrayBounds`: after successful encoding, mutate the exported top-level fixed Variant-array bound beyond VBA Long; both public EncodeRandom and DecodeRandom must reject the mutated declaration.
- [x] No runtime defect found in this audit; public stream codec entry points reconstruct/validate layouts before processing values or bytes. This is regression coverage for the exported-metadata mutation boundary.
- [ ] Execute focused/full Go tests, race, Vet, Windows native Automation/checkptr, and cross-compilation on actual runners; latest Actions runs still queue without runner assignment.
- Progress: grouped test commit `8a40bc7c397b778bee44305bc38a2940673c4c13`; no new test file and no runtime source change.


## 2026-12-21 — Typed UDT Get restores prior incomplete-EOF state

- [x] Extended the existing `TestGetFileUDTRecordDecodeFailureRestoresCursorAndLastLoc` regression: seed a prior `lastGetIncomplete` state before a complete Random record fails UDT ASCII decoding, then assert the failed typed Get preserves that state along with stream cursor and Random Loc.
- [x] No runtime change required; `GetFileUDTRecord` already snapshots and restores `lastGetIncomplete` on typed decode failure. The test now covers the full rollback contract.
- [ ] Run focused/full Go tests and Windows native Automation/checkptr once Actions runners are available.
- Progress: test commit `e808a2bf81fc1f4ff0772da991d2d91a4a484035`; grouped in the existing UDT layout test file.


## 2026-12-21 — Nested UDT Get decode failure atomicity

- [x] Added `TestGetFileUDTRecordNestedDecodeFailurePreservesDestinationAndGetState` to the existing UDT layout test file. It injects invalid ASCII bytes into a nested UDT member and verifies the failed typed Get restores stream position, preserves prior Random Loc and incomplete-Get state, and leaves the caller's nested destination value unchanged.
- [x] This exercises the recursive nested-UDT decode path separately from the existing scalar UDT decode-failure regression. No runtime change was indicated by source inspection.
- [ ] Execute focused/full Go tests and Windows native Automation/checkptr on an assigned CI runner.
- Progress: test commit `33cd29118a4adcfc857ace8e6cebc65a745a549a`; test remains grouped in `vba_udt_layout_test.go`.


## 2026-12-21 — Nested UDT array Get decode failure atomicity

- [x] Added `TestGetFileUDTRecordNestedUDTArrayDecodeFailurePreservesDestination` to the existing UDT layout test file. The first array element decodes successfully while the second contains invalid ASCII; the regression asserts no partially decoded element is published to the caller's destination.
- [x] The test also verifies stream cursor, prior Random Loc, and `lastGetIncomplete` are restored/preserved on failure. Source inspection confirms recursive array decoding operates on a clone and returns no updated value when a later element fails; no runtime change indicated.
- [ ] Execute focused/full Go tests and Windows native Automation/checkptr when Actions runners are assigned.
- Progress: test commit `908ee30c8924f49dd25d6193a77b3b05cf6d1488`; grouped in `vba_udt_layout_test.go`.


## 2026-12-21 — Multidimensional nested UDT array Get rollback

- [x] Strengthened the existing `TestGetFileUDTRecordNestedUDTArrayDecodeFailurePreservesDestination` in place: the nested UDT array now has two dimensions and four elements; the first three decode successfully and the fourth fails ASCII decoding.
- [x] Verify all four original destination elements remain unchanged, including elements whose temporary decoded values were processed before the failure. Also verify stream cursor, prior Random Loc, and `lastGetIncomplete` rollback/preservation.
- [ ] Execute focused/full Go tests and Windows native Automation/checkptr once Actions runners are assigned.
- Progress: test update commit `d23cc9a01fac47193eff067eb5d1f89e1fa0ae43`; reused existing test, no new file.


## 2026-12-21 — Fixed UDT array declaration mutation revalidation

- [x] Added `TestVBAUDTLayoutCodecRevalidatesMutatedFixedArrayBounds` to the existing `vba_udt_layout_test.go`: encode a valid fixed Long array, mutate its exported upper bound beyond VBA Long range, and assert both Encode and Decode reject the modified declaration.
- [x] Kept coverage grouped in the existing UDT test file; no new file or runtime change.
- [ ] Execute focused/full Go tests and Windows native Automation/checkptr once Actions runners are assigned.
- Progress: test commit `6888ff9a48b1f1ae807cdddee71a31d2e227eeb4`.
