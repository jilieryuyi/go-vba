# 2026-12-21 — Linux staging publication CI repair

## Trigger and evidence

Actions run [#26542](https://github.com/jilieryuyi/go-vba/actions/runs/50701687184) (run ID `50701687184`) was triggered by the Byte Variant-array coverage commit `6075113451d82f79ef507e5973096641422570f4`.

The run completed with failure. Windows formatting, native package tests, and the Vet command completed, but the validation gate rejected the 417 unsafe.Pointer diagnostics across 28 Windows-specific files. The Linux job also failed; it is not a validation pass.

## Linux source repairs

- `host_argument_transaction_staging_marker_linux.go`: `syscall.Linkat` is not exposed by Go's `syscall` package on the runner. Replaced it with the Linux `linkat(2)` syscall using the already-verified directory FD and dir-relative names. The operation remains no-replace (flags 0), preserving atomic publication and avoiding a path-based fallback. The temporary C strings remain alive through the syscall.
- `host_argument_transaction_registry_wal_fs_linux.go`: removed the unused `errors` import reported by Linux compilation.

Commits:
- `d818cfab8815031e029e5b624885999c5cd47343`
- `80d979321b9e3a12660cafd891806aad5b8ae783`

## Remaining failures and next actions

- Re-run CI on the repaired main HEAD; no follow-up run was returned by the commit-run lookup at the time of this update.
- Linux package tests exposed project-attribute policy regressions in `internal/project` and multiple Automation reference lifecycle/transaction regressions in `internal/runtime`, including a 10-minute package timeout. Inspect the first failing assertions and goroutine dump before changing behavior.
- Windows Vet still reports 417 possible misuse-of-unsafe.Pointer diagnostics across 28 files (155 production reports and 262 test reports in the baseline inventory). Continue ownership classification; do not disable the analyzer, blanket-suppress findings, or replace native pointer lifetimes with unrooted uintptr values.
- Keep tests consolidated in the existing module files.

No full CI pass is claimed. The two Linux compile blockers are source-fixed; runtime and Vet validation remain open.
