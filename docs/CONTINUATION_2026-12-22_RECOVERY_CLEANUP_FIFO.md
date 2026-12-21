# Recovery cleanup FIFO nonblocking follow-up — 2026-12-22

- [x] Portable recovery-lease marker removal now opens the candidate with the shared recovery-temp nonblocking flag after its initial regular-file check. This prevents a same-name FIFO replacement in the Lstat-to-open window from hanging cleanup on native non-Linux Unix targets; WASI/JS retain the zero flag because those targets do not expose native FIFO semantics.
- [x] Added a Unix-platform regression fixture to the existing `host_argument_platform_unix_test.go` that verifies FIFO entries are rejected and preserved by recovery marker removal. No new test file was added.
- [ ] The regression exercises rejection/preservation but does not deterministically inject replacement between Lstat and open; a dedicated invocation-scoped seam may be added if further auditing shows it is warranted.
- [ ] Run gofmt, focused/full Go tests, race, vet, Checkptr, and cross-builds on a functioning CI runner. No local execution evidence is claimed.
- CI observation: recent main-branch Actions runs were queued, not failed in executed test steps. Keep implementation work moving; distinguish queue/runner infrastructure from code failures.
- Progress: fallback marker open is now nonblocking against FIFO replacement; final portable pathname check-to-remove race remains documented and unchanged.

- [x] Strengthened the lease-marker regression from static FIFO rejection to deterministic Lstat-to-open replacement: a post-Lstat invocation hook swaps the inspected regular marker for a FIFO, then verifies the FIFO and displaced original inode are preserved.
- [x] Updated `docs/DEVELOPMENT_PLAN.md` with this incremental plan item and its pending validation gate.

- [x] Added a Linux test-only compile stub because the shared `unix` test file is also compiled on Linux even though the portable fallback helper is excluded there; Linux skips the fallback-specific test at runtime.
