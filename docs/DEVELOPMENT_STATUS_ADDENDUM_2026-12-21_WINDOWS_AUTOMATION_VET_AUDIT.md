# 2026-12-21 — Windows Automation vet audit continuation

## Scope and current checkpoint

- Target branch: `main`.
- HEAD inspected: `bf4c0238c3e673b5947cb2bbef21336c3207bb32`.
- Latest push run for this HEAD: [Actions run #26545](https://github.com/jilieryuyi/go-vba/actions/runs/50701777641), run ID `50701777641`; both Linux and Windows jobs were queued at inspection time. No result is claimed.
- Previous diagnostic run: [Actions run #26538](https://github.com/jilieryuyi/go-vba/actions/runs/50701340048). Its Windows job log contains 417 `possible misuse of unsafe.Pointer` diagnostics spanning 28 Windows-specific files (11 production files and 17 test files). The Linux job was still running when inspected.
- The earlier seven-site cleanup in `automation_variant_windows_test.go` remains a completed, narrowly scoped repair; it did not resolve the broader subsystem findings.
- Do not disable `unsafeptr`, suppress vet, or replace ABI pointers with fabricated values merely to make CI green.

## Incremental plan

- [x] A1 — Extract all 417 diagnostics and inventory them by file/subsystem; see [the detailed per-file inventory](DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_WINDOWS_UNSAFEPTR_INVENTORY.md). Per-site ownership classification remains open for A2–A4.
- [ ] A2 — Audit SAFEARRAY construction, decoding, copy, and cleanup paths; replace only conversions for which a lifetime-safe typed pointer/reference can be retained. Extend the existing SAFEARRAY module test files.
- [ ] A3 — Audit VARIANT, BYREF, and argument-marshalling paths; preserve native layout, aliasing, and ownership semantics. Extend existing module tests.
- [ ] A4 — Audit dispatch, Invoke, event-sink, and marshalled-interface paths; distinguish pointer identity from integer handles and retain owners across callbacks.
- [ ] A5 — Run Windows formatting, native tests, and vet after each coherent subsystem batch; then run Linux tests/race/vet and Windows amd64/arm64 cross-compilation. Record actual job steps and logs.

Progress: 1/5 audit/remediation work packages complete (20%); diagnostic extraction and per-file inventory are complete, while per-site semantic classification and code remediation remain open. The earlier seven-site VARIANT test cleanup is historical completed work and is not counted as completion of these five new packages.

## Current implementation continuation

- LP-03 / LP-06 Byte Variant-array round-trip coverage was added to the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file was created.
- Focused and full test execution for that regression remain unverified until Actions provides a completed run or a local test environment is available.
- After the compile/test baseline and pointer audit progress, continue the planned UDT member/array shapes, Get/Put cursor accounting, and failure-atomicity coverage. Keep tests in their existing module files.

## Validation rule

A queued or in-progress run is not a pass. A job-level green result is not a full workflow pass if the final enforcement step fails. Record Linux and Windows results independently, including formatting, tests, race, vet, and cross-compilation stages where applicable.
