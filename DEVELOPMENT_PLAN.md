# Current execution queue (refreshed 2026-12-28)

This section is the single active checklist. Dated entries below are retained as historical evidence; repeated unchecked items in those entries do not create separate work items. Update this checklist when new user-reported test results arrive. Do not infer a pass from source inspection or CI.

## Environment gate

- [x] Remote default branch is `main`; current branch tip is `ab6f8b02c21dc44200f9d55f6f6595986e4e3045` (plan-only commit), and latest reviewed code/test change is `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`. No production implementation change is present in the intervening commits. Receipt-reader coverage commits `33bc7d602ec55f84e3c288c96fc928ab0f524efc`, `674d48dadb96146fcfb3cd0d239e25c7370a0a17`, `24f4b7bb916c7e94b2d047d58e9eeb3d9469cf21`, `e03ba6b1ae9563729a5376eb41e578070b8da379`, `96978f203bee604c645e957653c8f85e7a11ab0b`, and `572533aaa7bbdd606f76459f71a09cd25e03634a` add Linux and portable receipt-reader coverage; no production implementation changed.
- [x] `go.mod` declares Go 1.26.
- [ ] Obtain a Bash checkout on Go 1.26. The assistant execution environment currently has no `go-vba` checkout, reports Go 1.23.2 linux/amd64, and cannot resolve `github.com`; no project tests can validly run there.

## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the only remote branch is `main`; current remote main tip is `ab6f8b02c21dc44200f9d55f6f6595986e4e3045`, with the latest code/test change at `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## Latest source-review notes (2026-12-28)

- [x] Rechecked the Linux receipt-journal reader: it opens with `O_NOFOLLOW|O_NONBLOCK`, rejects non-regular files, and delegates bounded frame parsing to the shared receipt-frame reader.
- [x] Rechecked the Linux recovery-lease marker reader: it opens with `O_NOFOLLOW|O_NONBLOCK`, rejects non-regular files, and enforces a 64 KiB maximum using a `LimitReader` with a one-byte overflow probe. The non-Linux reader retains its `Lstat`/`Open`/`SameFile` check and bounded read; its check-to-open race remains a documented fallback limitation.
- [x] Rechecked WAL refresh/replay staging: disk recovery is assembled in an isolated temporary WAL value and copied into the live handle only after snapshot loading, replay/repair, seek, and disk-state capture all succeed.
- [x] Add Linux-specific `TestRecoveryLeaseMarkerReaderEnforcesSizeLimit`, `TestRecoveryLeaseMarkerReaderRejectsSymlink`, and `TestRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking` in `host_argument_transaction_recovery_lease_marker_read_linux_test.go`. An isolated Bash harness using the current Linux reader source and these tests passed (Go 1.23.2, exit 0); this is not the repository's Go 1.26 test run.
- [x] Add fallback-specific `TestPortableRecoveryLeaseMarkerReaderEnforcesSizeLimit` and `TestPortableRecoveryLeaseMarkerReaderRejectsSymlink` in `host_argument_transaction_recovery_lease_marker_read_other_test.go`, covering the exact 64 KiB boundary, one-byte overflow, and symlink rejection. An isolated Bash harness using the fallback reader source and these tests passed on Linux with Go 1.23.2 (exit 0); this does not establish execution on a native fallback target or Go 1.26.
- [ ] Execute the Linux and fallback marker-reader test groups on Go 1.26. The fallback group must run on a target selecting the `!linux && !js && !wasip1` implementation.
- [x] Add Linux-specific `TestLinuxReceiptJournalReaderRejectsSymlink`, `TestLinuxReceiptJournalReaderRejectsFIFOWithoutBlocking`, and `TestLinuxReceiptJournalReaderRejectsDirectory` in `host_argument_transaction_mutation_receipt_read_linux_test.go`. An isolated Bash harness using the Linux receipt-reader source passed all three tests with Go 1.23.2 (exit 0); the frame parser was stubbed because these cases must reject before parsing.
- [x] Add `TestLinuxReceiptJournalReaderReadsRegularFile` and portable receipt-reader tests covering regular-file reads, symlink/directory rejection, plus a Unix-build-tagged FIFO rejection test in `host_argument_transaction_mutation_receipt_read_linux_positive_test.go`, `host_argument_transaction_mutation_receipt_read_other_test.go`, and `host_argument_transaction_mutation_receipt_read_other_unix_test.go`. The FIFO test uses the project's `golang.org/x/sys/unix` dependency and unblocks a potentially regressed blocking reader before failing. Isolated Bash harnesses passed (Linux group 4/4; portable fallback-reader group 4/4; Go 1.23.2, exit 0); the portable harness used a local Unix syscall shim. The frame parser was stubbed, and the portable group ran on Linux rather than a native fallback target; neither result is a Go 1.26 repository test.
- Review outcome: no confirmed production defect found; no implementation change is justified without a reproducible failing case. CI/Actions remain excluded.

## Active validation sequence