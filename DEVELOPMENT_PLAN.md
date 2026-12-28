# Current execution queue (refreshed 2026-12-28)

This section is the single active checklist. Dated entries below are retained as historical evidence; repeated unchecked items in those entries do not create separate work items. Update this checklist when new user-reported test results arrive. Do not infer a pass from source inspection or CI.

## Environment gate

- [x] Remote default branch is `main`; latest reviewed code/test change is `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`. Subsequent commits in this review sequence only maintain `DEVELOPMENT_PLAN.md`; no production implementation change is present. Receipt-reader coverage commits `33bc7d602ec55f84e3c288c96fc928ab0f524efc`, `674d48dadb96146fcfb3cd0d239e25c7370a0a17`, `24f4b7bb916c7e94b2d047d58e9eeb3d9469cf21`, `e03ba6b1ae9563729a5376eb41e578070b8da379`, `96978f203bee604c645e957653c8f85e7a11ab0b`, and `572533aaa7bbdd606f76459f71a09cd25e03634a` add Linux and portable receipt-reader coverage; no production implementation changed.
- [x] `go.mod` declares Go 1.26.
- [ ] Obtain a Bash checkout on Go 1.26. The assistant execution environment currently has no `go-vba` checkout, reports Go 1.23.2 linux/amd64, and cannot resolve `github.com`; no project tests can validly run there.

## 2026-12-28 — Recheck remote main and strengthen stale-lease handoff evidence

- [x] Reconfirm the only remote branch is `main`; latest reviewed code/test change remains `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`. Plan-only commits follow that code/test change.
- [x] Inspect commit `d28fbd1c7fec163dbff8aab43d3fb66f1e8c488a`: it strengthens `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` to require the precise `ErrHostArgumentTransactionMutationReceiptStaleEpoch` from the predecessor's `Release()`, and compares successor marker bytes before/after the stale release before validating the successor lease. This is test-only; no production behavior changed in that commit.
- [x] Re-read the updated integration test in `host_argument_test.go` and confirm its assertions cover durable receipt state/epoch, stale predecessor Save rejection, exact stale Release classification, byte-for-byte successor marker preservation, and successor lease validity.
- [ ] Execute `TestFileMutationReceiptStoreRejectsPreviousOwnerAfterLeaseTakeover` and adjacent lease lifecycle tests on Go 1.26 in the supported Bash environment. Source inspection is not a test pass.
- [ ] Keep the Go 1.26 environment gate open: this execution environment has Go 1.23.2, no repository checkout, and DNS resolution for `github.com` fails. A direct Bash `git ls-remote` attempt exited 128 with `Could not resolve host: github.com`; do not claim local Git status, tests, or commits.
- [ ] Resume with the active validation sequence above once a Go 1.26 checkout is available. Do not make production changes without a reproducible defect and runtime evidence.
- Verification boundary: no project test or vet command ran in this iteration. CI/Actions were not inspected.

---

## Latest source-review notes (2026-12-28)
