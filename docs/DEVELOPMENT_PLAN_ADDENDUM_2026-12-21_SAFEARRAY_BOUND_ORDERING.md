# 2026-12-21 — SAFEARRAY bound validation and Windows Automation audit continuation

Target branch: `main`
Checkpoint HEAD: `ad412a519d99a92e7979ae9765670b543558044a`

## Incremental plan

- [x] Inspect the current SAFEARRAY bound conversion path and confirm the Windows LONG endpoint range is checked before count conversion.
- [x] Reject `Upper < Lower` before unsigned subtraction. This prevents reversed extreme LONG endpoints from wrapping to a small positive `cElements`.
- [x] Add a regression for the reversed extreme pair `LONG_MAX..LONG_MIN` in the existing SAFEARRAY Windows test module; do not create another test file.
- [x] Record the code, regression, and plan/status commits in the main-branch history.
- [ ] Validate the current HEAD on Windows native Automation and Linux Go tests; the current push workflow is queued, not passed.
- [ ] Continue A2: review SAFEARRAY bounds, dimensions, element-count overflow, index mapping, nested-array ownership, and cleanup retry semantics. Add only demonstrated regressions to existing SAFEARRAY test files.
- [ ] Continue A3/A4 only after each SAFEARRAY ownership boundary is reconciled; retain native ABI semantics and do not suppress unsafe.Pointer diagnostics.
- [ ] Run Windows Vet/checkptr/native tests, Linux tests/race/vet, and Windows amd64/arm64 cross-compilation; record each result independently.

## Progress and acceptance

- SAFEARRAY reversed-bound implementation: complete.
- Regression coverage: complete in the existing SAFEARRAY test module.
- Documentation checkpoint: complete.
- A2 audit package: still in progress; the single bounds fix does not complete the package.
- Overall Windows Automation audit package: A1 inventory complete; A2–A5 remain open. Keep the previously recorded 1/5 (20%) package progress until a full package acceptance gate is met.
- CI: push run #26677 (run ID `50707350419`) for this HEAD is queued. Jobs `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` have no execution steps yet. No test pass is claimed.

## Relevant commits

- `dc1e774f88f2716fe13fbcd1cc02f4382ae148b9` — reject reversed SAFEARRAY bounds before unsigned count.
- `f30ed7f35e5a1249d85d870a871c5b1e69a5bec4` — regression for reversed extreme SAFEARRAY endpoints.
- `c8a8376612dd2dd82bba3c189aac06b4a408087a` — track the fix in the plan.
- `ad412a519d99a92e7979ae9765670b543558044a` — record the audit checkpoint.

## Test-file policy

Keep SAFEARRAY bounds, dimension, index, element, and lifecycle tests in the existing SAFEARRAY Windows test files. Do not add a one-off test file for an individual boundary.

## Follow-up — SAFEARRAY destroy callback ABI consistency

- [x] Reconcile SAFEARRAY test fakes with the production `safeArrayDestroyCall(uintptr) uintptr` contract. The SAFEARRAY descriptor is an opaque native COM handle, not Go-owned memory.
- [x] Correct all 11 stale test callback signatures in the existing `internal/runtime/automation_safearray_windows_test.go`; preserve uintptr identity comparisons and call forwarding.
- [ ] Validate Windows native test compilation and execution in Actions; do not mark this compile repair validated until the job runs.
- Commit: `1328610621fe4b73c654cd3f3ba34ad634f9401a`.
