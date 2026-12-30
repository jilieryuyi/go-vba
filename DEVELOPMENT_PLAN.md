

## 2026-12-30 — Inspect newest debug.log: root Race regression and missing focused Class stress result (main 1ff0ea8)

### Repository and incoming change
- [x] Verified `main` HEAD `1ff0ea8b10b2b47b9d972d6b23b319e1eac68994`, parent `441a8a82c99654a3a13730391215cc23380ce207`; commit message: `debug test`.
- [x] The incoming commit changes only root `debug.log`; no production or test source changed. Current log blob: `fc7787044cb0ceeec9cb57e2774d12fef7ef401a` (21,084 bytes). No CI/Actions information was accessed.

### Test evidence in the latest log
- [x] Bare `go vet`: exit 0.
- [x] `go test -timeout=60s`: exit 0, PASS (21.746s).
- [x] `go test ./... -count=1 -timeout=300s`: exit 0; all listed packages report `ok`, including `internal/interpreter`.
- [ ] `go test -race -timeout=60s`: exit 1. Root package test `TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory` failed because Load accepted the replacement directory / returned `govba: mutation receipt not found`. This is a distinct root-package test failure; it is not a Race detector report.
- [ ] `go vet ./...`: exit 1 with the Windows Automation `possible misuse of unsafe.Pointer` diagnostics (the log contains 197 diagnostic lines).
- [ ] This log does not contain the focused interpreter stress command `go test -race ./internal/interpreter -run 'TestReferencedClassLookupSynchronizesWithRegistration' -count=20 -timeout=300s`. Therefore this round provides no new focused Class race result; the previously reproduced P1 remains open and must not be considered fixed.

### Assessment and next gates
- [ ] Investigate the root-package mutation-receipt test failure separately, starting with its backing-directory replacement invariant and the exact test setup. Do not conflate it with the Class constructor data race.
- [ ] Re-run the focused interpreter Race stress test and preserve its complete output in the next root `debug*.log`; require a clean result before changing the Class P1 status.
- [ ] Continue the invocation-scoped execution-bindings design for Class construction, preserving nested construction, Class_Initialize, Host callback reentrancy, rollback, and Context Close/admission semantics. Avoid shared `EvaluationContext.Variables`/`Options` swaps and broad locks across user/Host callbacks.
- [ ] Audit the 197 `unsafe.Pointer` vet diagnostics independently; do not blanket-suppress them.

### Execution boundary
- [x] This review used remote GitHub reads to inspect `main`, the latest root log, and the incoming commit. No local Bash checkout was available, so no source patch, gofmt, or tests were executed by the assistant. Test outcomes above are transcribed from the committed `debug.log`.
- [ ] Keep user-facing test commands as plain Go commands without shell exit-code wrappers.
