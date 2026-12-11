# GoVBA continuation checkpoint — Windows Recovery Lease migration and CI evidence

Date: 2026-12-11

## Current implementation boundary

The latest source audit in `DEVLOG_2026-12-11_RECOVERY_LEASE_PLATFORM_AUDIT.md` remains authoritative:

- Linux Recovery Lease gate, marker, and fencing-epoch operations use a verified directory descriptor and descriptor-relative operations.
- Windows still routes several Recovery Lease operations through pathname-based `!linux` fallback code. Root identity checks do not close a hostile concurrent root-directory replacement race.
- The Windows transaction-store helper in `host_argument_transaction_store_directory_windows.go` already provides reusable NT handle-relative primitives for opening a pinned directory, opening child entries relative to it, publishing without replacement, and deleting through child handles. The separate transaction-store implementation is not evidence that Recovery Lease has migrated.

## Latest work observed

The latest commits on `main` are:

- `e5742fb` — record mixed-entry recovery cleanup test.
- `aaa87e7` — add `TestRecoveryTempCleanupContinuesAfterNonRegularEntry`: a FIFO is rejected and preserved while an independent regular orphan is still removed.
- `d525c52` — reject Linux FIFO recovery-temp entries.

These changes strengthen Linux fallback cleanup behavior and aggregate errors, but do not address the Windows root-handle race.

## CI evidence — run 23069

Push run `48733762924` (run number 23069) completed with failure for both jobs:

- `Test (Go 1.23)`, job `149809064189`.
- `Windows native Automation (Go 1.23)`, job `149809064462`.

The Jobs API returned `steps: null` and `logs_url: null` for both jobs. No runner execution or Go command is evidenced. This is not a source-level test failure and is not a passing validation run. Do not claim that formatting, compilation, unit tests, race tests, vet, or Windows native tests passed.

## Next implementation slice

Implement the Windows Recovery Lease root-handle migration as one coherent ownership boundary rather than adding more pathname identity checks:

1. Introduce a retained Recovery Lease root handle with identity/reparse-point validation, reusing the existing NT helper primitives where possible.
2. Convert gate acquisition and identity validation to operations relative to that retained handle.
3. Convert marker read, no-replace publication, and removal to operations relative to the same handle.
4. Convert fencing-epoch read, temporary creation, replacement/publication, and cleanup to the same handle.
5. Ensure all partial-failure cleanup remains handle-relative and preserves the original error together with cleanup errors.
6. Add Windows regressions for root rename/replacement, reparse-point rejection, gate identity, marker no-replace publication, epoch monotonicity, and cleanup after injected failures.
7. Preserve Linux descriptor-relative behavior and run the Linux regression suite.

## Acceptance and quality gate

No task is complete merely because code or tests were committed. Every test case must execute successfully. Required validation remains:

- `gofmt` on changed Go files.
- `go test ./...`.
- `go test -race ./...` where supported.
- `go vet ./...`.
- Windows native tests and Windows amd64/arm64 cross-compilation.
- Actionable CI step summaries and logs for each stage.

If Actions again fails before runner assignment, keep validation marked **unverified**, investigate runner provisioning, and do not weaken or skip checks to manufacture a green result.

## Scope constraints

GoVBA remains a VBA language/runtime implementation. Do not reimplement the user's existing Go Office kernel here; future Office integration belongs behind the Host Adapter boundary.
