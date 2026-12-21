# 2026-12-22 — Recovery Lease Release quarantine and durability continuation

## Plan checkpoint

- [x] Re-read the current `fileHostArgumentTransactionMutationBatchRecoveryLease.Release` state machine and its caller contract.
- [x] Confirm Release serializes through the operation gate, validates the pinned recovery root, compares the active marker bytes with the acquired lease record, and delegates identity-bound removal to `removeRecoveryEntryAtRoot`.
- [x] Confirm `removalPending` is set only after the removal helper succeeds; a directory-sync failure after removal remains retryable, and a retry with the marker absent performs the outstanding sync before marking the lease released.
- [x] Confirm the existing Linux same-content replacement regression exercises the removal helper's pre-quarantine interleaving and proves the replacement and original inode are preserved.
- [ ] Add an invocation-scoped Release-level seam and grouped end-to-end regression for a post-quarantine failure plus restore-name collision. Assert the returned error retains both causes, the replacement remains untouched, and the original marker remains available under its quarantine name. Keep the test in the existing recovery platform test file.
- [ ] Add Release-level directory-sync failure/retry coverage after successful removal, proving the second Release completes durability without treating an unrelated missing marker as the first owner's successful unlink.
- [ ] Continue the cross-platform temp-cleanup identity audit: trace every cleanup caller, carry validated entry identity into deletion where supported, and explicitly retain documented pathname race limits on portable Unix.
- [ ] Run focused recovery/WAL tests, full Linux tests, race, vet, Checkptr, Windows native Automation, macOS Unix validation, and supported cross-builds on actual runners.

## Source-level findings

The Release path currently distinguishes three states: active marker, marker removed but directory durability pending, and fully released. A failed removal does not advance the lease state. A successful unlink followed by a failed directory sync sets `removalPending`, so the retry can safely sync the same root even though the active marker is absent. This is an important invariant to preserve while adding failure injection.

The Linux helper-level regression `TestRecoveryLeaseMarkerQuarantinePreservesSameContentReplacement` covers a same-content inode replacement at the pre-quarantine boundary. It does not drive the complete Release state machine. The remaining gap is specifically the integration between quarantine restoration failure, the lease object's retry state, and error aggregation. Do not weaken fail-closed behavior or automatically delete a replacement marker to make the retry pass.

## CI evidence

- Main HEAD inspected: `5a6edb11a9dc7ce4a4663ec6b4185c7c3a7bab8f`.
- Push workflow run #28536 (ID `50917746668`) exists for that commit.
- Jobs: Linux Go 1.23 test, Windows native Automation Go 1.23, and macOS Unix validation Go 1.23. All three are queued with no steps and no logs.
- No test, race, vet, Checkptr, or native-platform pass is claimed. No executable diagnostics are available to fix yet; continue source/test development and inspect this run again when runners allocate.

## File organization

No new test file was added. Keep Recovery Lease regressions with the existing recovery tests in `host_argument_platform_linux_test.go` and shared host-argument tests in `host_argument_test.go`.